package servidor

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"chatempresarial/internal/almacen"
	"chatempresarial/internal/cliente"
	"chatempresarial/internal/cuentas"
	"chatempresarial/internal/dominio"
	"chatempresarial/internal/sesion"
)

// fastapiFalso imita el contrato de FastAPI (login, users, logout) y sirve
// también como Autenticador del servidor. Solo se usa en las pruebas.
type fastapiFalso struct {
	mu       sync.Mutex
	usuarios map[string]*cuentaFalsa
	tokens   map[string]*tokenFalso
	n        int
	caido    bool
}

type cuentaFalsa struct {
	id               int
	clave, rol, area string
	activo           bool
}

type tokenFalso struct {
	uid      int
	revocado bool
	vence    time.Time
}

func nuevoFastAPIFalso() *fastapiFalso {
	return &fastapiFalso{usuarios: map[string]*cuentaFalsa{}, tokens: map[string]*tokenFalso{}}
}

func (f *fastapiFalso) agregar(usuario, rol, area string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	f.usuarios[usuario] = &cuentaFalsa{id: f.n, clave: "clave-de-prueba-123", rol: rol, area: area, activo: true}
	return f.n
}

func (f *fastapiFalso) buscarID(id int) (string, *cuentaFalsa) {
	for u, c := range f.usuarios {
		if c.id == id {
			return u, c
		}
	}
	return "", nil
}

func (f *fastapiFalso) ValidarToken(_ context.Context, token string) (sesion.Sesion, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.caido {
		return sesion.Sesion{}, sesion.ErrAutenticacionNoDisponible
	}
	t := f.tokens[token]
	if t == nil || t.revocado || time.Now().After(t.vence) {
		return sesion.Sesion{}, sesion.ErrSesionInvalida
	}
	u, c := f.buscarID(t.uid)
	if c == nil || !c.activo {
		return sesion.Sesion{}, sesion.ErrSesionInvalida
	}
	return sesion.Sesion{UsuarioID: c.id, Usuario: u, Rol: c.rol, Area: c.area, VenceEn: t.vence}, nil
}

func (f *fastapiFalso) emitir(uid int, vence time.Time) string {
	f.n++
	tok := fmt.Sprintf("tok-%d-%d", uid, f.n)
	f.tokens[tok] = &tokenFalso{uid: uid, vence: vence}
	return tok
}

func (f *fastapiFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.caido {
		hj, _ := w.(http.Hijacker)
		conn, _, _ := hj.Hijack()
		conn.Close()
		return
	}
	responder := func(codigo int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(codigo)
		if v != nil {
			json.NewEncoder(w).Encode(v)
		}
	}
	quien := func() *cuentaFalsa {
		t := f.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		if t == nil || t.revocado {
			return nil
		}
		_, c := f.buscarID(t.uid)
		return c
	}
	cuerpo, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/login":
		var d struct{ Username, Password string }
		json.Unmarshal(cuerpo, &d)
		c := f.usuarios[d.Username]
		if c == nil || c.clave != d.Password || !c.activo {
			responder(401, map[string]string{"detail": "Credenciales no válidas"})
			return
		}
		responder(200, map[string]any{"access_token": f.emitir(c.id, time.Now().Add(15*time.Minute)), "token_type": "bearer", "expires_in": 900})
	case r.Method == http.MethodPost && r.URL.Path == "/logout":
		if t := f.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]; t != nil {
			t.revocado = true
		}
		responder(204, nil)
	case r.Method == http.MethodPost && r.URL.Path == "/users":
		if c := quien(); c == nil || c.rol != "ti" {
			responder(403, nil)
			return
		}
		var d struct{ Username, Password, Role, Area string }
		json.Unmarshal(cuerpo, &d)
		if f.usuarios[d.Username] != nil {
			responder(409, nil)
			return
		}
		f.n++
		f.usuarios[d.Username] = &cuentaFalsa{id: f.n, clave: d.Password, rol: d.Role, area: d.Area, activo: true}
		responder(201, map[string]any{"id": f.n, "username": d.Username, "role": d.Role, "area": d.Area, "active": true})
	case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/users/"):
		if c := quien(); c == nil || c.rol != "ti" {
			responder(403, nil)
			return
		}
		var id int
		fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/users/"), "%d", &id)
		_, c := f.buscarID(id)
		if c == nil {
			responder(404, nil)
			return
		}
		var d struct {
			Active *bool
			Role   *string
		}
		json.Unmarshal(cuerpo, &d)
		if d.Active != nil {
			c.activo = *d.Active
		}
		if d.Role != nil {
			c.rol = *d.Role
		}
		for _, t := range f.tokens {
			if t.uid == id {
				t.revocado = true
			}
		}
		responder(200, map[string]any{"id": id})
	default:
		responder(404, nil)
	}
}

// entorno levanta FastAPI falso y el servidor de chat sobre TLS.
type entorno struct {
	t    *testing.T
	auth *fastapiFalso
	repo *almacen.RepositorioMemoria
	srv  *ServidorChat
	chat *httptest.Server
	api  *httptest.Server
	ca   []byte
}

func nuevoEntorno(t *testing.T) *entorno {
	t.Helper()
	e := &entorno{t: t, auth: nuevoFastAPIFalso(), repo: almacen.NuevoRepositorioMemoria()}
	e.srv = NuevoServidor("", e.repo, cuentas.NuevoGestorCuentas(e.repo), e.auth, log.New(io.Discard, "", 0))
	e.chat = httptest.NewTLSServer(e.srv.Handler())
	e.api = httptest.NewTLSServer(e.auth)
	e.ca = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: e.chat.Certificate().Raw})
	t.Cleanup(func() { e.chat.Close(); e.api.Close() })
	return e
}

// usuario crea la cuenta en FastAPI falso y su perfil en el chat.
func (e *entorno) usuario(nombre, rol, area string, sede int) {
	id := e.auth.agregar(nombre, rol, area)
	s, _ := e.repo.BuscarSede(context.Background(), sede)
	u, err := dominio.NuevoUsuario(id, nombre, strings.Title(strings.ReplaceAll(nombre, ".", " ")), rol, area, true, s)
	if err != nil {
		e.t.Fatal(err)
	}
	e.repo.GuardarUsuario(context.Background(), u)
}

func (e *entorno) nuevoCliente() *cliente.ClienteChat {
	c, err := cliente.NuevoClienteChat(strings.Replace(e.chat.URL, "https://", "wss://", 1)+"/chat", e.api.URL, e.ca)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// entrar inicia sesión y conecta.
func (e *entorno) entrar(usuario string) *cliente.ClienteChat {
	e.t.Helper()
	c := e.nuevoCliente()
	if err := c.IniciarSesion(usuario, "clave-de-prueba-123"); err != nil {
		e.t.Fatalf("login %s: %v", usuario, err)
	}
	if err := c.Conectar(); err != nil {
		e.t.Fatalf("conectar %s: %v", usuario, err)
	}
	e.t.Cleanup(func() { c.Desconectar() })
	return c
}

// canal crea un canal como supervisor y agrega miembros.
func (e *entorno) canal(sup *cliente.ClienteChat, nombre string, miembros ...string) int {
	e.t.Helper()
	s, err := sup.CrearCanal(nombre)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, m := range miembros {
		if err := sup.AgregarMiembro(s.ID, m); err != nil {
			e.t.Fatal(err)
		}
	}
	return s.ID
}

// base crea el escenario típico: TI, supervisora y empleados de Ventas y Soporte.
func base(t *testing.T) *entorno {
	e := nuevoEntorno(t)
	e.usuario("carla.ruiz", "ti", "TI", 1)
	e.usuario("ana.perez", "supervisor", "Ventas", 2)
	e.usuario("jorge.mora", "empleado", "Ventas", 1)
	e.usuario("diego.leon", "empleado", "Ventas", 2)
	e.usuario("sofia.vera", "supervisor", "Soporte", 1)
	e.usuario("pedro.gomez", "empleado", "Soporte", 2)
	return e
}

func esperarMensaje(t *testing.T, c *cliente.ClienteChat, d time.Duration) (string, bool) {
	t.Helper()
	select {
	case m := <-c.RecibirMensajes():
		return m.Texto, true
	case <-time.After(d):
		return "", false
	}
}

func codigo(err error) int {
	if e, ok := err.(*cliente.ErrorServidor); ok {
		return e.Codigo
	}
	if err == cliente.ErrSesionVencida {
		return 401
	}
	if err == nil {
		return 200
	}
	return -1
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
