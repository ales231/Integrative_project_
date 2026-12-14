// Package gui es la interfaz gráfica del chat empresarial. Es un servidor web
// local, que solo escucha en 127.0.0.1, y muestra sus pantallas en una ventana
// propia de Edge o Chrome (modo aplicación).
//
// El paquete no tiene lógica del chat: cada pantalla pide datos y llama a un
// método de cliente.ClienteChat, que habla con el servidor Go por WSS y con
// FastAPI por HTTPS. Aquí solo se traducen los errores a los mensajes que ve
// la persona.
package gui

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"chatempresarial/internal/cliente"
	"chatempresarial/internal/protocolo"
)

//go:embed web
var archivosWeb embed.FS

const (
	cookieLlave   = "chat_gui"
	maxCuerpo     = 64 << 10 // un mensaje ocupa como máximo 4096 bytes
	maxRecibidos  = 100
	esperaCierre  = 5 * time.Second
	limiteHistori = 100
)

// Fabrica crea un ClienteChat nuevo para cada inicio de sesión.
type Fabrica func() (*cliente.ClienteChat, error)

// Aplicacion atiende las pantallas de la interfaz y guarda la sesión abierta
// en este equipo (una sola a la vez, como el cliente de consola).
type Aplicacion struct {
	fabrica   Fabrica
	red       InfoRed
	llave     string
	direccion string // 127.0.0.1:puerto, fijado por Preparar
	eventos   *difusor

	reconexion sync.Mutex // evita dos reconexiones a la vez

	mu        sync.Mutex
	cli       *cliente.ClienteChat
	fin       chan struct{}
	recibidos []protocolo.Mensaje
}

// NuevaAplicacion crea la aplicación con una llave aleatoria que solo conoce
// la ventana que se abre al iniciar (otros programas del equipo no pueden
// usar la interfaz).
func NuevaAplicacion(f Fabrica, red InfoRed) (*Aplicacion, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return &Aplicacion{fabrica: f, red: red, llave: hex.EncodeToString(b), eventos: nuevoDifusor(esperaCierre)}, nil
}

// Preparar toma la dirección del listener y devuelve la URL de entrada de la
// ventana, con la llave.
func (a *Aplicacion) Preparar(ln net.Listener) string {
	a.direccion = ln.Addr().String()
	return "http://" + a.direccion + "/?llave=" + a.llave
}

// Cerrada se cierra cuando la ventana lleva unos segundos cerrada.
func (a *Aplicacion) Cerrada() <-chan struct{} { return a.eventos.vacio }

// Handler devuelve las rutas de la interfaz, protegidas.
func (a *Aplicacion) Handler() http.Handler {
	web, _ := fs.Sub(archivosWeb, "web")
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", a.inicio(web))
	m.Handle("GET /recursos/", http.StripPrefix("/recursos/", http.FileServerFS(web)))
	m.HandleFunc("GET /api/info", a.verInfo)
	m.HandleFunc("GET /api/sesion", a.verSesion)
	m.HandleFunc("POST /api/sesion", a.iniciarSesion)
	m.HandleFunc("DELETE /api/sesion", a.cerrarSesion)
	m.HandleFunc("POST /api/reconectar", a.reconectar)
	m.HandleFunc("GET /api/eventos", a.escucharEventos)
	m.HandleFunc("GET /api/recibidos", a.verRecibidos)
	m.HandleFunc("POST /api/mensajes/canal", a.enviarCanal)
	m.HandleFunc("POST /api/mensajes/directo", a.enviarDirecto)
	m.HandleFunc("GET /api/historial", a.historial)
	m.HandleFunc("GET /api/salas", a.salas)
	m.HandleFunc("GET /api/conectados", a.conectados)
	m.HandleFunc("POST /api/canales", a.crearCanal)
	m.HandleFunc("POST /api/miembros", a.agregarMiembro)
	m.HandleFunc("POST /api/miembros/quitar", a.quitarMiembro)
	m.HandleFunc("POST /api/cuentas", a.crearCuenta)
	m.HandleFunc("POST /api/cuentas/desactivar", a.desactivarCuenta)
	m.HandleFunc("POST /api/cuentas/rol", a.asignarRol)
	m.HandleFunc("GET /api/estadisticas", a.estadisticas)
	return a.proteger(m)
}

// proteger aplica las reglas de seguridad de la interfaz local:
//   - solo atiende el host 127.0.0.1:puerto (evita DNS rebinding);
//   - exige la cookie con la llave, salvo en la URL de entrada;
//   - en POST y DELETE exige que el Origin sea la misma interfaz (CSRF);
//   - fija CSP sin scripts externos ni en línea, y no guarda caché.
func (a *Aplicacion) proteger(sig http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		if r.Host != a.direccion {
			http.Error(w, "Dirección no permitida.", http.StatusForbidden)
			return
		}
		entrada := r.Method == http.MethodGet && r.URL.Path == "/" && r.URL.Query().Has("llave")
		if !entrada && !a.cookieValida(r) {
			http.Error(w, "Abra la interfaz con el programa gui del chat empresarial.", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("Origin") != "http://"+a.direccion {
			http.Error(w, "Origen no permitido.", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxCuerpo)
		sig.ServeHTTP(w, r)
	})
}

func (a *Aplicacion) cookieValida(r *http.Request) bool {
	c, err := r.Cookie(cookieLlave)
	return err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(a.llave)) == 1
}

// inicio entrega la página. Con ?llave= válida guarda la cookie y quita la
// llave de la barra de direcciones.
func (a *Aplicacion) inicio(web fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("llave") {
			if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("llave")), []byte(a.llave)) != 1 {
				http.Error(w, "La llave de la interfaz no es válida. Ciérrela y ábrala de nuevo.", http.StatusForbidden)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: cookieLlave, Value: a.llave, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		http.ServeFileFS(w, r, web, "index.html")
	}
}

// respuesta es lo que reciben las pantallas. Tipo indica cómo mostrarla:
// exito, credenciales, sesion, servicio, datos, permiso o error.
type respuesta struct {
	OK      bool   `json:"ok"`
	Tipo    string `json:"tipo,omitempty"`
	Mensaje string `json:"mensaje,omitempty"`
	Datos   any    `json:"datos,omitempty"`
}

func escribir(w http.ResponseWriter, codigo int, r respuesta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(codigo)
	json.NewEncoder(w).Encode(r)
}

func exito(w http.ResponseWriter, mensaje string, datos any) {
	escribir(w, http.StatusOK, respuesta{OK: true, Tipo: "exito", Mensaje: mensaje, Datos: datos})
}

func fallo(w http.ResponseWriter, err error) {
	tipo, mensaje, codigo := Clasificar(err)
	escribir(w, codigo, respuesta{Tipo: tipo, Mensaje: mensaje})
}

func datoInvalido(w http.ResponseWriter, mensaje string) {
	escribir(w, http.StatusBadRequest, respuesta{Tipo: "datos", Mensaje: mensaje})
}

// leer decodifica el cuerpo JSON de una pantalla.
func leer(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		datoInvalido(w, "Los datos enviados no tienen el formato esperado. Revise el formulario.")
		return false
	}
	return true
}

// sesion devuelve el ClienteChat de la sesión abierta.
func (a *Aplicacion) sesion() (*cliente.ClienteChat, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cli == nil {
		return nil, cliente.ErrSesionVencida
	}
	return a.cli, nil
}

// operar ejecuta f con la sesión abierta y responde.
func (a *Aplicacion) operar(w http.ResponseWriter, mensaje string, f func(c *cliente.ClienteChat) (any, error)) {
	c, err := a.sesion()
	if err != nil {
		fallo(w, err)
		return
	}
	datos, err := f(c)
	if errors.Is(err, cliente.ErrServidorNoDisponible) && a.asegurarConexion(c) == nil {
		datos, err = f(c) // «Reintentar» después de que el servidor volvió
	}
	if err != nil {
		fallo(w, err)
		return
	}
	exito(w, mensaje, datos)
}

// asegurarConexion vuelve a conectar con el mismo token si no hay conexión.
func (a *Aplicacion) asegurarConexion(c *cliente.ClienteChat) error {
	a.reconexion.Lock()
	defer a.reconexion.Unlock()
	if c.Conectado() {
		return nil
	}
	if !c.SesionVigente() {
		return cliente.ErrSesionVencida
	}
	return c.Conectar()
}

type datosSesion struct {
	Perfil  protocolo.Perfil `json:"perfil"`
	VenceEn time.Time        `json:"vence_en"`
}

func (a *Aplicacion) verInfo(w http.ResponseWriter, r *http.Request) {
	exito(w, "", a.red)
}

// verSesion dice si ya hay una sesión abierta (por ejemplo, tras recargar la
// ventana). No tener sesión es normal: responde 200 con ok=false.
func (a *Aplicacion) verSesion(w http.ResponseWriter, r *http.Request) {
	c, err := a.sesion()
	if err != nil || !c.SesionVigente() {
		escribir(w, http.StatusOK, respuesta{Tipo: "sin_sesion"})
		return
	}
	exito(w, "", datosSesion{c.Perfil(), c.VenceEn()})
}

// iniciarSesion (login): la clave va de la ventana a FastAPI a través de
// ClienteChat y no se guarda.
func (a *Aplicacion) iniciarSesion(w http.ResponseWriter, r *http.Request) {
	var d struct {
		Usuario string `json:"usuario"`
		Clave   string `json:"clave"`
	}
	if !leer(w, r, &d) {
		return
	}
	c, err := a.fabrica()
	if err != nil {
		fallo(w, err)
		return
	}
	err = c.IniciarSesion(d.Usuario, d.Clave)
	d.Clave = ""
	if err == nil {
		if err = c.Conectar(); err != nil {
			c.Desconectar() // revoca en FastAPI el token que no se pudo usar
		}
	}
	if err != nil {
		fallo(w, err)
		return
	}
	fin := make(chan struct{})
	a.mu.Lock()
	anterior, finAnterior := a.cli, a.fin
	a.cli, a.fin, a.recibidos = c, fin, nil
	a.mu.Unlock()
	if anterior != nil {
		close(finAnterior)
		anterior.Desconectar()
	}
	go a.escuchar(c, fin)
	exito(w, "", datosSesion{c.Perfil(), c.VenceEn()})
}

// cerrarSesion (RF-SW-02.14): avisa al servidor, revoca el token en FastAPI y
// borra la sesión de la memoria.
func (a *Aplicacion) cerrarSesion(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	c, fin := a.cli, a.fin
	a.cli, a.fin, a.recibidos = nil, nil, nil
	a.mu.Unlock()
	if c == nil {
		exito(w, "La sesión ya estaba cerrada.", nil)
		return
	}
	close(fin)
	duracion, err := c.Desconectar()
	minutos := int(duracion.Round(time.Minute) / time.Minute)
	if err != nil {
		escribir(w, http.StatusOK, respuesta{OK: true, Tipo: "servicio", Datos: map[string]int{"duracion_min": minutos},
			Mensaje: "La sesión se cerró en este equipo, pero el servicio de autenticación no confirmó el cierre. El token vence solo en 15 minutos como máximo."})
		return
	}
	exito(w, "Sesión cerrada. Duró "+strconv.Itoa(minutos)+" min.", map[string]int{"duracion_min": minutos})
}

// Cerrar cierra la sesión abierta, si hay una, al terminar el programa.
func (a *Aplicacion) Cerrar() {
	a.mu.Lock()
	c, fin := a.cli, a.fin
	a.cli, a.fin = nil, nil
	a.mu.Unlock()
	if c != nil {
		close(fin)
		c.Desconectar()
	}
}

// reconectar es el botón «Reintentar» cuando se perdió la conexión.
func (a *Aplicacion) reconectar(w http.ResponseWriter, r *http.Request) {
	a.operar(w, "Conexión restablecida.", func(c *cliente.ClienteChat) (any, error) { return nil, a.asegurarConexion(c) })
}

// escuchar pasa a la ventana los mensajes nuevos (RF-SW-02.3) y los avisos del
// servidor. Si la conexión se cae, usa la reconexión de ClienteChat.
func (a *Aplicacion) escuchar(c *cliente.ClienteChat, fin <-chan struct{}) {
	for {
		select {
		case <-fin:
			return
		case m := <-c.RecibirMensajes():
			if m.AutorID == c.Perfil().ID {
				continue // el servidor también reenvía a quien escribe su propio mensaje
			}
			a.mu.Lock()
			if a.cli == c {
				a.recibidos = append(a.recibidos, m)
				if len(a.recibidos) > maxRecibidos {
					a.recibidos = a.recibidos[len(a.recibidos)-maxRecibidos:]
				}
			}
			a.mu.Unlock()
			a.eventos.publicar("mensaje", m)
		case av := <-c.Avisos():
			if av.Tipo == protocolo.AvisoSesionCerrada {
				a.eventos.publicar("sesion", map[string]string{"mensaje": frase(av.Mensaje)})
				continue
			}
			a.eventos.publicar("conexion", map[string]any{"estado": "perdida"})
			a.reconexion.Lock()
			err := c.Reconectar(func(intento, total int) {
				a.eventos.publicar("conexion", map[string]any{"estado": "reconectando", "intento": intento, "total": total})
			})
			a.reconexion.Unlock()
			if err != nil {
				tipo, mensaje, _ := Clasificar(err)
				a.eventos.publicar("conexion", map[string]any{"estado": "fallida", "tipo": tipo, "mensaje": mensaje})
			} else {
				a.eventos.publicar("conexion", map[string]any{"estado": "restablecida"})
			}
		}
	}
}

func (a *Aplicacion) verRecibidos(w http.ResponseWriter, r *http.Request) {
	a.operar(w, "", func(c *cliente.ClienteChat) (any, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		return append([]protocolo.Mensaje{}, a.recibidos...), nil
	})
}

// RF-SW-02.1
func (a *Aplicacion) enviarCanal(w http.ResponseWriter, r *http.Request) {
	var d protocolo.DatosEnviar
	if !leer(w, r, &d) {
		return
	}
	if d.SalaID <= 0 {
		datoInvalido(w, "Elija el canal al que quiere escribir.")
		return
	}
	a.operar(w, "Mensaje enviado.", func(c *cliente.ClienteChat) (any, error) { return c.EnviarMensaje(d.SalaID, d.Texto) })
}

// RF-SW-02.2
func (a *Aplicacion) enviarDirecto(w http.ResponseWriter, r *http.Request) {
	var d protocolo.DatosDirecto
	if !leer(w, r, &d) {
		return
	}
	a.operar(w, "Mensaje directo enviado.", func(c *cliente.ClienteChat) (any, error) { return c.EnviarDirecto(d.Destino, d.Texto) })
}

// RF-SW-02.4
func (a *Aplicacion) historial(w http.ResponseWriter, r *http.Request) {
	sala, err := strconv.Atoi(r.URL.Query().Get("sala"))
	if err != nil || sala <= 0 {
		datoInvalido(w, "Elija el canal o chat que quiere consultar.")
		return
	}
	a.operar(w, "", func(c *cliente.ClienteChat) (any, error) { return c.PedirHistorial(sala, limiteHistori) })
}

// RF-SW-02.5
func (a *Aplicacion) salas(w http.ResponseWriter, r *http.Request) {
	a.operar(w, "", func(c *cliente.ClienteChat) (any, error) { return c.ListarSalas() })
}

// RF-SW-02.6
func (a *Aplicacion) conectados(w http.ResponseWriter, r *http.Request) {
	a.operar(w, "", func(c *cliente.ClienteChat) (any, error) { return c.VerConectados() })
}

// RF-SW-02.7
func (a *Aplicacion) crearCanal(w http.ResponseWriter, r *http.Request) {
	var d protocolo.DatosCrearCanal
	if !leer(w, r, &d) {
		return
	}
	a.operar(w, "Canal creado.", func(c *cliente.ClienteChat) (any, error) { return c.CrearCanal(d.Nombre) })
}

// RF-SW-02.8
func (a *Aplicacion) agregarMiembro(w http.ResponseWriter, r *http.Request) {
	var d protocolo.DatosMiembro
	if !leer(w, r, &d) {
		return
	}
	if d.SalaID <= 0 {
		datoInvalido(w, "Elija el canal.")
		return
	}
	a.operar(w, "Miembro agregado.", func(c *cliente.ClienteChat) (any, error) { return nil, c.AgregarMiembro(d.SalaID, d.Usuario) })
}

// RF-SW-02.9
func (a *Aplicacion) quitarMiembro(w http.ResponseWriter, r *http.Request) {
	var d protocolo.DatosMiembro
	if !leer(w, r, &d) {
		return
	}
	if d.SalaID <= 0 {
		datoInvalido(w, "Elija el canal.")
		return
	}
	a.operar(w, "Miembro quitado del canal.", func(c *cliente.ClienteChat) (any, error) { return nil, c.QuitarMiembro(d.SalaID, d.Usuario) })
}

// RF-SW-02.10
func (a *Aplicacion) crearCuenta(w http.ResponseWriter, r *http.Request) {
	var d struct {
		Usuario string `json:"usuario"`
		Nombre  string `json:"nombre"`
		Clave   string `json:"clave"`
		Rol     string `json:"rol"`
		Area    string `json:"area"`
		SedeID  int    `json:"sede_id"`
	}
	if !leer(w, r, &d) {
		return
	}
	clave := d.Clave
	d.Clave = ""
	a.operar(w, "Cuenta creada. Entregue la contraseña inicial a la persona en privado.", func(c *cliente.ClienteChat) (any, error) {
		return c.CrearCuenta(d.Usuario, d.Nombre, clave, d.Rol, d.Area, d.SedeID)
	})
}

// RF-SW-02.11
func (a *Aplicacion) desactivarCuenta(w http.ResponseWriter, r *http.Request) {
	var d protocolo.DatosUsuario
	if !leer(w, r, &d) {
		return
	}
	a.operar(w, "Cuenta desactivada. Su sesión se cierra en menos de 60 segundos y su historial se conserva.",
		func(c *cliente.ClienteChat) (any, error) { return nil, c.DesactivarCuenta(d.Usuario) })
}

// RF-SW-02.12
func (a *Aplicacion) asignarRol(w http.ResponseWriter, r *http.Request) {
	var d protocolo.DatosAsignarRol
	if !leer(w, r, &d) {
		return
	}
	a.operar(w, "Rol asignado. Se aplica cuando la persona vuelva a iniciar sesión.",
		func(c *cliente.ClienteChat) (any, error) { return nil, c.AsignarRol(d.Usuario, d.Rol) })
}

// RF-SW-02.13
func (a *Aplicacion) estadisticas(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	desde, hasta := q.Get("desde"), q.Get("hasta")
	for _, f := range []string{desde, hasta} {
		if _, err := time.Parse("2006-01-02", f); err != nil {
			datoInvalido(w, "Elija las fechas Desde y Hasta.")
			return
		}
	}
	if hasta < desde {
		datoInvalido(w, "La fecha Hasta no puede ser anterior a Desde.")
		return
	}
	a.operar(w, "", func(c *cliente.ClienteChat) (any, error) { return c.VerEstadisticas(desde, hasta) })
}
