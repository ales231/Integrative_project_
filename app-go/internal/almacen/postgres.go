package almacen

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib" // controlador "pgx" para database/sql

	"chatempresarial/internal/dominio"
	"chatempresarial/internal/protocolo"
)

//go:embed esquema.sql
var esquema string

// RepositorioPostgres implementa Repositorio con PostgreSQL.
type RepositorioPostgres struct {
	db *sql.DB
}

// AbrirPostgres conecta con la URL indicada y aplica el esquema.
func AbrirPostgres(ctx context.Context, url string) (*RepositorioPostgres, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, fmt.Errorf("URL de PostgreSQL no válida: %w", err)
	}
	db.SetMaxOpenConns(20)
	db.SetConnMaxIdleTime(time.Minute)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("no se pudo conectar con PostgreSQL: %w", err)
	}
	if _, err := db.ExecContext(ctx, esquema); err != nil {
		db.Close()
		return nil, fmt.Errorf("no se pudo aplicar el esquema: %w", err)
	}
	return &RepositorioPostgres{db: db}, nil
}

// traducir convierte los errores del controlador en errores del paquete.
func traducir(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoEncontrado
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		if pg.Code == "23505" {
			return ErrDuplicado
		}
		return fmt.Errorf("error de la base de datos: %s", pg.Message)
	}
	return fmt.Errorf("%w: %v", ErrNoDisponible, err)
}

// GuardarMensaje inserta el mensaje y le asigna su ID.
func (r *RepositorioPostgres) GuardarMensaje(ctx context.Context, m *protocolo.Mensaje) error {
	return traducir(r.db.QueryRowContext(ctx,
		`INSERT INTO mensajes (sala_id, autor_id, texto, sede_origen, enviado_en) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		m.SalaID, m.AutorID, m.Texto, m.SedeOrigen, m.EnviadoEn).Scan(&m.ID))
}

// HistorialSala devuelve los últimos mensajes, del más antiguo al más reciente.
func (r *RepositorioPostgres) HistorialSala(ctx context.Context, salaID, limite int) ([]protocolo.Mensaje, error) {
	filas, err := r.db.QueryContext(ctx, `
		SELECT * FROM (
			SELECT m.id, m.sala_id, s.nombre, s.tipo, m.autor_id, u.usuario, u.nombre, m.texto, m.sede_origen, m.enviado_en
			FROM mensajes m JOIN usuarios u ON u.id = m.autor_id JOIN salas s ON s.id = m.sala_id
			WHERE m.sala_id = $1 ORDER BY m.enviado_en DESC, m.id DESC LIMIT $2
		) t ORDER BY enviado_en ASC, id ASC`, salaID, limite)
	if err != nil {
		return nil, traducir(err)
	}
	defer filas.Close()
	var lista []protocolo.Mensaje
	for filas.Next() {
		var m protocolo.Mensaje
		if err := filas.Scan(&m.ID, &m.SalaID, &m.SalaNombre, &m.SalaTipo, &m.AutorID, &m.Autor, &m.AutorNombre, &m.Texto, &m.SedeOrigen, &m.EnviadoEn); err != nil {
			return nil, traducir(err)
		}
		lista = append(lista, m)
	}
	return lista, traducir(filas.Err())
}

const columnasUsuario = `u.id, u.usuario, u.nombre, u.rol, u.area, u.activo, s.id, s.nombre, s.ciudad`

func escanearUsuario(f interface{ Scan(...any) error }) (*dominio.Usuario, error) {
	var (
		id                int
		usuario, nombre   string
		rol, area         string
		activo            bool
		sedeID            sql.NullInt64
		sedeNom, sedeCiud sql.NullString
	)
	if err := f.Scan(&id, &usuario, &nombre, &rol, &area, &activo, &sedeID, &sedeNom, &sedeCiud); err != nil {
		return nil, traducir(err)
	}
	var sede *dominio.Sede
	if sedeID.Valid {
		sede = dominio.NuevaSede(int(sedeID.Int64), sedeNom.String, sedeCiud.String)
	}
	return dominio.NuevoUsuario(id, usuario, nombre, rol, area, activo, sede)
}

// BuscarUsuario busca por nombre de usuario corporativo.
func (r *RepositorioPostgres) BuscarUsuario(ctx context.Context, usuario string) (*dominio.Usuario, error) {
	return escanearUsuario(r.db.QueryRowContext(ctx,
		`SELECT `+columnasUsuario+` FROM usuarios u LEFT JOIN sedes s ON s.id = u.sede_id WHERE u.usuario = $1`, usuario))
}

// BuscarUsuarioPorID busca por el ID de FastAPI.
func (r *RepositorioPostgres) BuscarUsuarioPorID(ctx context.Context, id int) (*dominio.Usuario, error) {
	return escanearUsuario(r.db.QueryRowContext(ctx,
		`SELECT `+columnasUsuario+` FROM usuarios u LEFT JOIN sedes s ON s.id = u.sede_id WHERE u.id = $1`, id))
}

// GuardarUsuario crea o actualiza el perfil.
func (r *RepositorioPostgres) GuardarUsuario(ctx context.Context, u *dominio.Usuario) error {
	var sede any
	if u.Sede() != nil {
		sede = u.Sede().ID()
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO usuarios (id, usuario, nombre, rol, area, activo, sede_id) VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET usuario = EXCLUDED.usuario, nombre = EXCLUDED.nombre, rol = EXCLUDED.rol,
			area = EXCLUDED.area, activo = EXCLUDED.activo, sede_id = EXCLUDED.sede_id`,
		u.ID(), u.Usuario(), u.Nombre(), u.Rol(), u.Area(), u.Activo(), sede)
	return traducir(err)
}

// BuscarSede devuelve la sede con ese ID.
func (r *RepositorioPostgres) BuscarSede(ctx context.Context, id int) (*dominio.Sede, error) {
	var nombre, ciudad string
	if err := r.db.QueryRowContext(ctx, `SELECT nombre, ciudad FROM sedes WHERE id = $1`, id).Scan(&nombre, &ciudad); err != nil {
		return nil, traducir(err)
	}
	return dominio.NuevaSede(id, nombre, ciudad), nil
}

// GuardarSala crea la sala (si no tiene ID) y reemplaza su lista de miembros.
func (r *RepositorioPostgres) GuardarSala(ctx context.Context, s *dominio.Sala) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return traducir(err)
	}
	defer tx.Rollback()
	if s.ID() == 0 {
		var id int
		if err := tx.QueryRowContext(ctx, `INSERT INTO salas (nombre, tipo, area) VALUES ($1,$2,$3) RETURNING id`,
			s.Nombre(), s.Tipo(), s.Area()).Scan(&id); err != nil {
			return traducir(err)
		}
		s.AsignarID(id)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM miembros WHERE sala_id = $1`, s.ID()); err != nil {
		return traducir(err)
	}
	for _, uid := range s.Miembros() {
		if _, err := tx.ExecContext(ctx, `INSERT INTO miembros (sala_id, usuario_id) VALUES ($1,$2)`, s.ID(), uid); err != nil {
			return traducir(err)
		}
	}
	return traducir(tx.Commit())
}

func (r *RepositorioPostgres) cargarMiembros(ctx context.Context, s *dominio.Sala) error {
	filas, err := r.db.QueryContext(ctx, `SELECT usuario_id FROM miembros WHERE sala_id = $1`, s.ID())
	if err != nil {
		return traducir(err)
	}
	defer filas.Close()
	for filas.Next() {
		var uid int
		if err := filas.Scan(&uid); err != nil {
			return traducir(err)
		}
		s.CargarMiembro(uid)
	}
	return traducir(filas.Err())
}

func (r *RepositorioPostgres) buscarSalaDonde(ctx context.Context, condicion string, valor any) (*dominio.Sala, error) {
	var (
		id                 int
		nombre, tipo, area string
	)
	if err := r.db.QueryRowContext(ctx, `SELECT id, nombre, tipo, area FROM salas WHERE `+condicion, valor).Scan(&id, &nombre, &tipo, &area); err != nil {
		return nil, traducir(err)
	}
	s := dominio.NuevaSala(id, nombre, tipo, area)
	return s, r.cargarMiembros(ctx, s)
}

// BuscarSala devuelve la sala con sus miembros.
func (r *RepositorioPostgres) BuscarSala(ctx context.Context, id int) (*dominio.Sala, error) {
	return r.buscarSalaDonde(ctx, "id = $1", id)
}

// BuscarSalaPorNombre devuelve la sala con ese nombre.
func (r *RepositorioPostgres) BuscarSalaPorNombre(ctx context.Context, nombre string) (*dominio.Sala, error) {
	return r.buscarSalaDonde(ctx, "lower(nombre) = lower($1)", nombre)
}

// SalasDeUsuario devuelve las salas donde el usuario es miembro.
func (r *RepositorioPostgres) SalasDeUsuario(ctx context.Context, usuarioID int) ([]*dominio.Sala, error) {
	filas, err := r.db.QueryContext(ctx, `
		SELECT s.id FROM salas s JOIN miembros m ON m.sala_id = s.id WHERE m.usuario_id = $1 ORDER BY s.id`, usuarioID)
	if err != nil {
		return nil, traducir(err)
	}
	var ids []int
	for filas.Next() {
		var id int
		if err := filas.Scan(&id); err != nil {
			filas.Close()
			return nil, traducir(err)
		}
		ids = append(ids, id)
	}
	filas.Close()
	salas := make([]*dominio.Sala, 0, len(ids))
	for _, id := range ids {
		s, err := r.BuscarSala(ctx, id)
		if err != nil {
			return nil, err
		}
		salas = append(salas, s)
	}
	return salas, nil
}

// GuardarMetrica registra un evento sin datos de personas.
func (r *RepositorioPostgres) GuardarMetrica(ctx context.Context, evento string, valor float64, sede string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO metricas (evento, valor, sede) VALUES ($1,$2,$3)`, evento, valor, sede)
	return traducir(err)
}

// ResumenUso calcula los totales del periodo [desde, hasta).
func (r *RepositorioPostgres) ResumenUso(ctx context.Context, desde, hasta time.Time) (protocolo.ResumenUso, error) {
	res := protocolo.ResumenUso{MensajesPorSede: map[string]int{}, MensajesPorHora: map[int]int{}}
	filas, err := r.db.QueryContext(ctx, `
		SELECT sede_origen, EXTRACT(HOUR FROM enviado_en AT TIME ZONE 'America/Guayaquil')::int, count(*)
		FROM mensajes WHERE enviado_en >= $1 AND enviado_en < $2 GROUP BY 1, 2`, desde, hasta)
	if err != nil {
		return res, traducir(err)
	}
	for filas.Next() {
		var sede string
		var hora, n int
		if err := filas.Scan(&sede, &hora, &n); err != nil {
			filas.Close()
			return res, traducir(err)
		}
		res.MensajesPorSede[sede] += n
		res.MensajesPorHora[hora] += n
	}
	filas.Close()
	var lat, dur sql.NullFloat64
	var maxCon sql.NullFloat64
	err = r.db.QueryRowContext(ctx, `
		SELECT avg(valor) FILTER (WHERE evento = 'latencia_ms'),
		       max(valor) FILTER (WHERE evento = 'conectados'),
		       avg(valor) FILTER (WHERE evento = 'duracion_sesion_min')
		FROM metricas WHERE creado_en >= $1 AND creado_en < $2`, desde, hasta).Scan(&lat, &maxCon, &dur)
	if err != nil {
		return res, traducir(err)
	}
	res.LatenciaPromedioMs, res.MaxConectados, res.DuracionSesionMin = lat.Float64, int(maxCon.Float64), dur.Float64
	return res, nil
}

// Cerrar libera las conexiones.
func (r *RepositorioPostgres) Cerrar() error { return r.db.Close() }
