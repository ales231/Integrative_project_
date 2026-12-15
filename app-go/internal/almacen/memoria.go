package almacen

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"chatempresarial/internal/dominio"
	"chatempresarial/internal/protocolo"
)

// RepositorioMemoria implementa Repositorio en memoria. Solo se usa en las
// pruebas unitarias; el servidor usa RepositorioPostgres.
type RepositorioMemoria struct {
	mu        sync.Mutex
	usuarios  map[int]*dominio.Usuario
	sedes     map[int]*dominio.Sede
	salas     map[int]*dominio.Sala
	mensajes  []protocolo.Mensaje
	metricas  []metrica
	siguiente int
	Caida     bool // simula una base de datos caída (prueba CP-24)
}

type metrica struct {
	evento string
	valor  float64
	en     time.Time
}

// NuevoRepositorioMemoria crea el repositorio con las dos sedes.
func NuevoRepositorioMemoria() *RepositorioMemoria {
	return &RepositorioMemoria{
		usuarios: map[int]*dominio.Usuario{}, salas: map[int]*dominio.Sala{},
		sedes: map[int]*dominio.Sede{1: dominio.NuevaSede(1, "Quito", "Quito"), 2: dominio.NuevaSede(2, "Guayaquil", "Guayaquil")},
	}
}

func (r *RepositorioMemoria) revisar() error {
	if r.Caida {
		return ErrNoDisponible
	}
	return nil
}

func copiaSala(s *dominio.Sala) *dominio.Sala {
	c := dominio.NuevaSala(s.ID(), s.Nombre(), s.Tipo(), s.Area())
	for _, id := range s.Miembros() {
		c.CargarMiembro(id)
	}
	return c
}

func (r *RepositorioMemoria) GuardarMensaje(_ context.Context, m *protocolo.Mensaje) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.revisar(); err != nil {
		return err
	}
	m.ID = len(r.mensajes) + 1
	r.mensajes = append(r.mensajes, *m)
	return nil
}

func (r *RepositorioMemoria) HistorialSala(_ context.Context, salaID, limite int) ([]protocolo.Mensaje, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.revisar(); err != nil {
		return nil, err
	}
	var lista []protocolo.Mensaje
	for _, m := range r.mensajes {
		if m.SalaID == salaID {
			if u := r.usuarios[m.AutorID]; u != nil {
				m.Autor, m.AutorNombre = u.Usuario(), u.Nombre()
			}
			lista = append(lista, m)
		}
	}
	sort.SliceStable(lista, func(i, j int) bool { return lista[i].EnviadoEn.Before(lista[j].EnviadoEn) })
	if len(lista) > limite {
		lista = lista[len(lista)-limite:]
	}
	return lista, nil
}

func (r *RepositorioMemoria) BuscarUsuario(_ context.Context, usuario string) (*dominio.Usuario, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.revisar(); err != nil {
		return nil, err
	}
	for _, u := range r.usuarios {
		if u.Usuario() == usuario {
			c := *u
			return &c, nil
		}
	}
	return nil, ErrNoEncontrado
}

func (r *RepositorioMemoria) BuscarUsuarioPorID(_ context.Context, id int) (*dominio.Usuario, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.revisar(); err != nil {
		return nil, err
	}
	if u, ok := r.usuarios[id]; ok {
		c := *u
		return &c, nil
	}
	return nil, ErrNoEncontrado
}

func (r *RepositorioMemoria) GuardarUsuario(_ context.Context, u *dominio.Usuario) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.revisar(); err != nil {
		return err
	}
	for id, otro := range r.usuarios {
		if id != u.ID() && otro.Usuario() == u.Usuario() {
			return ErrDuplicado
		}
	}
	c := *u
	r.usuarios[u.ID()] = &c
	return nil
}

func (r *RepositorioMemoria) BuscarSede(_ context.Context, id int) (*dominio.Sede, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.sedes[id]; ok {
		return s, nil
	}
	return nil, ErrNoEncontrado
}

func (r *RepositorioMemoria) GuardarSala(_ context.Context, s *dominio.Sala) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.revisar(); err != nil {
		return err
	}
	if s.ID() == 0 {
		for _, otra := range r.salas {
			if strings.EqualFold(otra.Nombre(), s.Nombre()) {
				return ErrDuplicado
			}
		}
		r.siguiente++
		s.AsignarID(r.siguiente)
	}
	r.salas[s.ID()] = copiaSala(s)
	return nil
}

func (r *RepositorioMemoria) BuscarSala(_ context.Context, id int) (*dominio.Sala, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.revisar(); err != nil {
		return nil, err
	}
	if s, ok := r.salas[id]; ok {
		return copiaSala(s), nil
	}
	return nil, ErrNoEncontrado
}

func (r *RepositorioMemoria) BuscarSalaPorNombre(_ context.Context, nombre string) (*dominio.Sala, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.revisar(); err != nil {
		return nil, err
	}
	for _, s := range r.salas {
		if strings.EqualFold(s.Nombre(), nombre) {
			return copiaSala(s), nil
		}
	}
	return nil, ErrNoEncontrado
}

func (r *RepositorioMemoria) SalasDeUsuario(_ context.Context, usuarioID int) ([]*dominio.Sala, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.revisar(); err != nil {
		return nil, err
	}
	var lista []*dominio.Sala
	for _, s := range r.salas {
		if s.EsMiembro(usuarioID) {
			lista = append(lista, copiaSala(s))
		}
	}
	sort.Slice(lista, func(i, j int) bool { return lista[i].ID() < lista[j].ID() })
	return lista, nil
}

func (r *RepositorioMemoria) GuardarMetrica(_ context.Context, evento string, valor float64, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.revisar(); err != nil {
		return err
	}
	r.metricas = append(r.metricas, metrica{evento, valor, time.Now()})
	return nil
}

// ContarMetricas devuelve cuántas métricas hay de un evento (para CP-34).
func (r *RepositorioMemoria) ContarMetricas(evento string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, m := range r.metricas {
		if m.evento == evento {
			n++
		}
	}
	return n
}

// horaEcuador es la hora oficial de Ecuador continental (UTC-5, sin horario de
// verano). Las estadísticas por hora se cuentan en hora local, igual que
// PostgreSQL con AT TIME ZONE 'America/Guayaquil'; los mensajes se guardan en
// UTC. Se usa una zona fija para no depender de la base tzdata en Windows.
var horaEcuador = time.FixedZone("ECT", -5*60*60)

func (r *RepositorioMemoria) ResumenUso(_ context.Context, desde, hasta time.Time) (protocolo.ResumenUso, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res := protocolo.ResumenUso{MensajesPorSede: map[string]int{}, MensajesPorHora: map[int]int{}}
	if err := r.revisar(); err != nil {
		return res, err
	}
	for _, m := range r.mensajes {
		if !m.EnviadoEn.Before(desde) && m.EnviadoEn.Before(hasta) {
			res.MensajesPorSede[m.SedeOrigen]++
			res.MensajesPorHora[m.EnviadoEn.In(horaEcuador).Hour()]++
		}
	}
	var suma, n, dsum, dn float64
	for _, m := range r.metricas {
		if m.en.Before(desde) || !m.en.Before(hasta) {
			continue
		}
		switch m.evento {
		case "latencia_ms":
			suma, n = suma+m.valor, n+1
		case "conectados":
			if int(m.valor) > res.MaxConectados {
				res.MaxConectados = int(m.valor)
			}
		case "duracion_sesion_min":
			dsum, dn = dsum+m.valor, dn+1
		}
	}
	if n > 0 {
		res.LatenciaPromedioMs = suma / n
	}
	if dn > 0 {
		res.DuracionSesionMin = dsum / dn
	}
	return res, nil
}

func (r *RepositorioMemoria) Cerrar() error { return nil }
