package gui

import (
	"encoding/json"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"chatempresarial/internal/cliente"
)

// app crea la aplicación con una fábrica dada y su servidor de prueba.
func app(t *testing.T, f Fabrica) (*Aplicacion, *httptest.Server) {
	t.Helper()
	a, err := NuevaAplicacion(f, InfoRed{EsteEquipo: "192.168.10.31", Servidor: "192.168.10.20:8443", Autenticacion: "192.168.10.20:8000"})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a.Preparar(ln)
	s := &httptest.Server{Listener: ln, Config: &http.Server{Handler: a.Handler()}}
	s.Start()
	t.Cleanup(s.Close)
	return a, s
}

func pedir(t *testing.T, s *httptest.Server, metodo, ruta, cuerpo string, conLlave bool, a *Aplicacion) (*http.Response, respuesta) {
	t.Helper()
	req, _ := http.NewRequest(metodo, s.URL+ruta, strings.NewReader(cuerpo))
	if conLlave {
		req.AddCookie(&http.Cookie{Name: cookieLlave, Value: a.llave})
	}
	if metodo != http.MethodGet {
		req.Header.Set("Origin", s.URL)
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r respuesta
	json.NewDecoder(resp.Body).Decode(&r)
	return resp, r
}

func sinFabrica() (*cliente.ClienteChat, error) { return nil, errors.New("no se usa") }

func TestSinLlaveNoEntra(t *testing.T) {
	a, s := app(t, sinFabrica)
	for _, ruta := range []string{"/", "/api/salas", "/recursos/app.js"} {
		if resp, _ := pedir(t, s, http.MethodGet, ruta, "", false, a); resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s sin llave: código %d, se esperaba 403", ruta, resp.StatusCode)
		}
	}
	if resp, _ := pedir(t, s, http.MethodGet, "/?llave=equivocada", "", false, a); resp.StatusCode != http.StatusForbidden {
		t.Errorf("llave equivocada: código %d", resp.StatusCode)
	}
}

func TestLlaveDaCookieYPagina(t *testing.T) {
	a, s := app(t, sinFabrica)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cli.Get(s.URL + "/?llave=" + a.llave)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("código %d, se esperaba 303", resp.StatusCode)
	}
	var c *http.Cookie
	for _, x := range resp.Cookies() {
		if x.Name == cookieLlave {
			c = x
		}
	}
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie no protegida: %+v", c)
	}
	if resp, _ := pedir(t, s, http.MethodGet, "/", "", true, a); resp.StatusCode != http.StatusOK ||
		!strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Errorf("página: código %d, CSP %q", resp.StatusCode, resp.Header.Get("Content-Security-Policy"))
	}
}

func TestHostYOrigenAjenos(t *testing.T) {
	a, s := app(t, sinFabrica)
	req, _ := http.NewRequest(http.MethodGet, s.URL+"/api/info", nil)
	req.Host = "atacante.example:80"
	req.AddCookie(&http.Cookie{Name: cookieLlave, Value: a.llave})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("host ajeno: código %d", resp.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodPost, s.URL+"/api/sesion", strings.NewReader(`{}`))
	req.Header.Set("Origin", "https://atacante.example")
	req.AddCookie(&http.Cookie{Name: cookieLlave, Value: a.llave})
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("origen ajeno: código %d", resp.StatusCode)
	}
}

func TestOperacionSinSesionPideIniciar(t *testing.T) {
	a, s := app(t, sinFabrica)
	resp, r := pedir(t, s, http.MethodGet, "/api/salas", "", true, a)
	if resp.StatusCode != http.StatusUnauthorized || r.Tipo != "sesion" {
		t.Errorf("sin sesión: código %d tipo %q", resp.StatusCode, r.Tipo)
	}
}

func TestDatosInvalidos(t *testing.T) {
	a, s := app(t, sinFabrica)
	casos := []struct{ metodo, ruta, cuerpo string }{
		{http.MethodPost, "/api/sesion", `{"usuario": 5}`},
		{http.MethodPost, "/api/mensajes/canal", `{"sala_id": 0, "texto": "hola"}`},
		{http.MethodGet, "/api/historial?sala=abc", ""},
		{http.MethodGet, "/api/estadisticas?desde=2026-12-10&hasta=2026-12-01", ""},
	}
	for _, c := range casos {
		resp, r := pedir(t, s, c.metodo, c.ruta, c.cuerpo, true, a)
		if resp.StatusCode != http.StatusBadRequest || r.Tipo != "datos" || r.Mensaje == "" {
			t.Errorf("%s %s: código %d tipo %q", c.metodo, c.ruta, resp.StatusCode, r.Tipo)
		}
	}
}

// fastAPI levanta un FastAPI falso por HTTPS que responde /login con codigo.
func fastAPI(t *testing.T, codigo int) (url string, ca []byte) {
	t.Helper()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(codigo)
		w.Write([]byte(`{"detail":"x"}`))
	}))
	t.Cleanup(s.Close)
	ca = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
	return s.URL, ca
}

func TestLoginContrasenaIncorrecta(t *testing.T) {
	url, ca := fastAPI(t, http.StatusUnauthorized)
	a, s := app(t, func() (*cliente.ClienteChat, error) {
		return cliente.NuevoClienteChat("wss://127.0.0.1:1/chat", url, ca)
	})
	resp, r := pedir(t, s, http.MethodPost, "/api/sesion", `{"usuario":"ana.perez","clave":"equivocada-123"}`, true, a)
	if resp.StatusCode != http.StatusUnauthorized || r.Tipo != "credenciales" {
		t.Errorf("código %d tipo %q mensaje %q", resp.StatusCode, r.Tipo, r.Mensaje)
	}
}

func TestLoginFastAPICaido(t *testing.T) {
	caido := httptest.NewTLSServer(http.NotFoundHandler())
	url := caido.URL
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caido.Certificate().Raw})
	caido.Close() // FastAPI apagado
	a, s := app(t, func() (*cliente.ClienteChat, error) {
		return cliente.NuevoClienteChat("wss://127.0.0.1:1/chat", url, ca)
	})
	resp, r := pedir(t, s, http.MethodPost, "/api/sesion", `{"usuario":"ana.perez","clave":"una-clave-larga"}`, true, a)
	if resp.StatusCode != http.StatusServiceUnavailable || r.Tipo != "servicio" || !strings.Contains(r.Mensaje, "FastAPI") {
		t.Errorf("código %d tipo %q mensaje %q", resp.StatusCode, r.Tipo, r.Mensaje)
	}
}

func TestClasificar(t *testing.T) {
	casos := []struct {
		err  error
		tipo string
	}{
		{cliente.ErrCredenciales, "credenciales"},
		{cliente.ErrSesionVencida, "sesion"},
		{cliente.ErrSinSesion, "sesion"},
		{cliente.ErrAuthNoDisponible, "servicio"},
		{cliente.ErrServidorNoDisponible, "servicio"},
		{&cliente.ErrorServidor{Codigo: 403, Mensaje: "no tiene permiso"}, "permiso"},
		{&cliente.ErrorServidor{Codigo: 409, Mensaje: "ya existe un canal con ese nombre"}, "datos"},
		{&cliente.ErrorServidor{Codigo: 504, Mensaje: "el servidor no respondió a tiempo"}, "servicio"},
		{errors.New("algo raro"), "error"},
	}
	for _, c := range casos {
		if tipo, msg, _ := Clasificar(c.err); tipo != c.tipo || msg == "" {
			t.Errorf("%v: tipo %q, se esperaba %q", c.err, tipo, c.tipo)
		}
	}
	if got := frase("ya existe un canal con ese nombre"); got != "Ya existe un canal con ese nombre." {
		t.Errorf("frase: %q", got)
	}
}

func TestVentanaCerradaTerminaPrograma(t *testing.T) {
	d := nuevoDifusor(50 * time.Millisecond)
	_, salir := d.suscribir()
	_, salir2 := d.suscribir() // recarga de la página: dos conexiones a la vez
	salir()
	select {
	case <-d.vacio:
		t.Fatal("se cerró con una ventana abierta")
	case <-time.After(120 * time.Millisecond):
	}
	salir2()
	select {
	case <-d.vacio:
	case <-time.After(time.Second):
		t.Fatal("no detectó la ventana cerrada")
	}
}
