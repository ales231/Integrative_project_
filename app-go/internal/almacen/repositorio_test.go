package almacen

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"chatempresarial/internal/dominio"
	"chatempresarial/internal/protocolo"
)

// La misma batería se aplica al repositorio en memoria y a PostgreSQL, así
// las pruebas del servidor (que usan memoria) valen también para la base real.
// PostgreSQL se prueba solo si CHAT_DB_URL_PRUEBA apunta a una base vacía de
// pruebas (sus tablas se vacían al empezar).

func repositorios(t *testing.T) map[string]Repositorio {
	repos := map[string]Repositorio{"memoria": NuevoRepositorioMemoria()}
	if url := os.Getenv("CHAT_DB_URL_PRUEBA"); url != "" {
		pg, err := AbrirPostgres(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pg.db.Exec("TRUNCATE mensajes, miembros, salas, usuarios, metricas RESTART IDENTITY CASCADE"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pg.Cerrar() })
		repos["postgres"] = pg
	} else {
		t.Log("CHAT_DB_URL_PRUEBA no está definida: se omite PostgreSQL")
	}
	return repos
}

func TestRepositorio(t *testing.T) {
	for nombre, r := range repositorios(t) {
		t.Run(nombre, func(t *testing.T) { probarRepositorio(t, r) })
	}
}

func probarRepositorio(t *testing.T, r Repositorio) {
	ctx := context.Background()
	gye, err := r.BuscarSede(ctx, 2)
	if err != nil || gye.Nombre() != "Guayaquil" {
		t.Fatalf("sede 2: %v", err)
	}
	if _, err := r.BuscarSede(ctx, 99); !errors.Is(err, ErrNoEncontrado) {
		t.Errorf("sede 99: %v", err)
	}
	ana, _ := dominio.NuevoUsuario(10, "ana.perez", "Ana Pérez", "supervisor", "Ventas", true, gye)
	jorge, _ := dominio.NuevoUsuario(11, "jorge.mora", "Jorge Mora", "empleado", "Ventas", true, gye)
	for _, u := range []*dominio.Usuario{ana, jorge} {
		if err := r.GuardarUsuario(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	otro, _ := dominio.NuevoUsuario(12, "ana.perez", "Otra", "empleado", "Ventas", true, gye)
	if err := r.GuardarUsuario(ctx, otro); !errors.Is(err, ErrDuplicado) {
		t.Errorf("usuario repetido: %v", err)
	}
	jorge.CambiarRol("supervisor")
	r.GuardarUsuario(ctx, jorge) // actualizar
	if u, err := r.BuscarUsuario(ctx, "jorge.mora"); err != nil || u.Rol() != "supervisor" || u.Sede().Nombre() != "Guayaquil" {
		t.Errorf("actualizar usuario: %v", err)
	}
	if u, err := r.BuscarUsuarioPorID(ctx, 10); err != nil || u.Usuario() != "ana.perez" {
		t.Errorf("por ID: %v", err)
	}
	if _, err := r.BuscarUsuario(ctx, "noexiste"); !errors.Is(err, ErrNoEncontrado) {
		t.Errorf("inexistente: %v", err)
	}

	sala := dominio.NuevaSala(0, "Ventas", dominio.TipoCanal, "Ventas")
	sala.AgregarMiembro(ana)
	if err := r.GuardarSala(ctx, sala); err != nil || sala.ID() == 0 {
		t.Fatalf("guardar sala: %v", err)
	}
	if err := r.GuardarSala(ctx, dominio.NuevaSala(0, "Ventas", dominio.TipoCanal, "Ventas")); !errors.Is(err, ErrDuplicado) {
		t.Errorf("canal repetido: %v", err)
	}
	sala.AgregarMiembro(jorge)
	r.GuardarSala(ctx, sala)
	if s, err := r.BuscarSala(ctx, sala.ID()); err != nil || len(s.Miembros()) != 2 {
		t.Errorf("miembros: %v", err)
	}
	sala.QuitarMiembro(jorge.ID())
	r.GuardarSala(ctx, sala)
	if s, _ := r.BuscarSalaPorNombre(ctx, "Ventas"); s == nil || s.EsMiembro(jorge.ID()) {
		t.Error("no se quitó el miembro")
	}
	if l, _ := r.SalasDeUsuario(ctx, ana.ID()); len(l) != 1 {
		t.Errorf("salas de ana: %d", len(l))
	}
	if l, _ := r.SalasDeUsuario(ctx, jorge.ID()); len(l) != 0 {
		t.Errorf("salas de jorge: %d", len(l))
	}
	if _, err := r.BuscarSala(ctx, 999); !errors.Is(err, ErrNoEncontrado) {
		t.Errorf("sala 999: %v", err)
	}

	base := time.Now().Add(-10 * time.Minute).Truncate(time.Second) // PostgreSQL guarda microsegundos
	for i := 0; i < 5; i++ {
		m := &protocolo.Mensaje{SalaID: sala.ID(), AutorID: ana.ID(), Texto: "m", SedeOrigen: "Guayaquil", EnviadoEn: base.Add(time.Duration(i) * time.Minute)}
		if err := r.GuardarMensaje(ctx, m); err != nil || m.ID == 0 {
			t.Fatalf("mensaje: %v", err)
		}
	}
	l, err := r.HistorialSala(ctx, sala.ID(), 3)
	if err != nil || len(l) != 3 || !l[0].EnviadoEn.Before(l[2].EnviadoEn) || l[2].AutorNombre != "Ana Pérez" {
		t.Fatalf("historial: %d %v", len(l), err)
	}
	if !l[2].EnviadoEn.Equal(base.Add(4 * time.Minute)) {
		t.Error("el historial debe traer los más recientes")
	}
	r.GuardarMetrica(ctx, "latencia_ms", 10, "Guayaquil")
	r.GuardarMetrica(ctx, "latencia_ms", 30, "Guayaquil")
	r.GuardarMetrica(ctx, "conectados", 4, "Guayaquil")
	r.GuardarMetrica(ctx, "duracion_sesion_min", 6, "Guayaquil")
	res, err := r.ResumenUso(ctx, base.Add(-time.Hour), base.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if res.MensajesPorSede["Guayaquil"] != 5 || res.MaxConectados != 4 || res.LatenciaPromedioMs != 20 || res.DuracionSesionMin != 6 {
		t.Errorf("resumen: %+v", res)
	}
}

// TestSinColumnasDeClave es la parte de CP-29 sobre la base: la aplicación
// no tiene ninguna columna donde guardar contraseñas.
func TestSinColumnasDeClave(t *testing.T) {
	url := os.Getenv("CHAT_DB_URL_PRUEBA")
	if url == "" {
		t.Skip("CHAT_DB_URL_PRUEBA no está definida")
	}
	pg, err := AbrirPostgres(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Cerrar()
	var n int
	pg.db.QueryRow(`SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public'
		AND (column_name ILIKE '%clave%' OR column_name ILIKE '%pass%' OR column_name ILIKE '%hash%' OR column_name ILIKE '%token%')`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d columnas parecen guardar claves", n)
	}
}

func TestBaseNoDisponible(t *testing.T) {
	if _, err := AbrirPostgres(context.Background(), "postgres://nadie:x@127.0.0.1:1/x?sslmode=disable&connect_timeout=2"); err == nil {
		t.Fatal("debía fallar")
	}
	m := NuevoRepositorioMemoria()
	m.Caida = true
	if _, err := m.HistorialSala(context.Background(), 1, 10); !errors.Is(err, ErrNoDisponible) {
		t.Fatalf("memoria caída: %v", err)
	}
}
