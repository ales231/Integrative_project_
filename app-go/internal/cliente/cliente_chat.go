// Package cliente contiene la interfaz de consola y la comunicación del cliente
// con FastAPI (inicio de sesión y cuentas) y con el servidor de chat (WSS).
package cliente

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"chatempresarial/internal/dominio"
	"chatempresarial/internal/protocolo"
)

// Errores que la consola muestra con un mensaje propio.
var (
	ErrCredenciales         = errors.New("usuario o clave incorrectos. Revise los datos")
	ErrAuthNoDisponible     = errors.New("autenticación no disponible. Intente en unos minutos")
	ErrServidorNoDisponible = errors.New("servidor no disponible. Revise la red o intente en unos minutos")
	ErrSinSesion            = errors.New("no hay una sesión iniciada. Inicie sesión")
	ErrSesionVencida        = errors.New("su sesión venció. Inicie sesión de nuevo")
)

// ErrorServidor es un error que devolvió el servidor o FastAPI con su código.
type ErrorServidor struct {
	Codigo  int
	Mensaje string
}

func (e *ErrorServidor) Error() string { return e.Mensaje }

const (
	esperaRespuesta    = 10 * time.Second
	intentosReconexion = 5
	pausaReconexion    = 5 * time.Second
)

var formatoArea = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ClienteChat inicia sesión con FastAPI, mantiene la conexión WSS con el
// servidor, arma las peticiones y se reconecta si la conexión se cae.
type ClienteChat struct {
	servidorURL string
	authURL     string
	http        *http.Client
	marcador    *websocket.Dialer

	mu         sync.Mutex
	token      string
	venceEn    time.Time
	conexion   *websocket.Conn
	perfil     protocolo.Perfil
	siguiente  int
	pendientes map[int]chan protocolo.Respuesta
	escritura  sync.Mutex
	saliendo   bool

	mensajes chan protocolo.Mensaje
	avisos   chan Aviso
}

// Aviso es un evento que la consola debe mostrar: sesión cerrada por el
// servidor o conexión perdida.
type Aviso struct {
	Tipo    string // "sesion_cerrada" o "desconectado"
	Mensaje string
}

// NuevoClienteChat crea el cliente. caPEM es el certificado de la CA del
// laboratorio, que firmó los certificados del servidor y de FastAPI.
func NuevoClienteChat(servidorURL, authURL string, caPEM []byte) (*ClienteChat, error) {
	if u, err := url.Parse(servidorURL); err != nil || u.Scheme != "wss" || u.Host == "" {
		return nil, errors.New("CHAT_SERVIDOR_URL debe ser una dirección wss://, por ejemplo wss://192.168.1.10:8443/chat")
	}
	if u, err := url.Parse(authURL); err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("FASTAPI_URL debe ser una dirección https://, por ejemplo https://192.168.1.10:8000")
	}
	grupo := x509.NewCertPool()
	if !grupo.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("el archivo de CHAT_CA_FILE no contiene un certificado válido")
	}
	tlsCfg := &tls.Config{RootCAs: grupo, MinVersion: tls.VersionTLS12}
	return &ClienteChat{
		servidorURL: servidorURL, authURL: strings.TrimRight(authURL, "/"),
		http:       &http.Client{Timeout: esperaRespuesta, Transport: &http.Transport{TLSClientConfig: tlsCfg}},
		marcador:   &websocket.Dialer{TLSClientConfig: tlsCfg, HandshakeTimeout: esperaRespuesta},
		pendientes: map[int]chan protocolo.Respuesta{},
		mensajes:   make(chan protocolo.Mensaje, 100), avisos: make(chan Aviso, 10),
	}, nil
}

// llamarAPI hace una petición JSON a FastAPI.
func (c *ClienteChat) llamarAPI(metodo, ruta string, cuerpo any, token string) (int, []byte, error) {
	var lector io.Reader
	if cuerpo != nil {
		b, err := json.Marshal(cuerpo)
		if err != nil {
			return 0, nil, err
		}
		lector = bytes.NewReader(b)
	}
	pet, err := http.NewRequest(metodo, c.authURL+ruta, lector)
	if err != nil {
		return 0, nil, err
	}
	pet.Header.Set("Content-Type", "application/json")
	if token != "" {
		pet.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(pet)
	if err != nil {
		return 0, nil, ErrAuthNoDisponible
	}
	defer resp.Body.Close()
	datos, _ := io.ReadAll(io.LimitReader(resp.Body, 65536))
	return resp.StatusCode, datos, nil
}

// IniciarSesion envía usuario y clave solo a FastAPI y guarda el token en
// memoria. La clave no se guarda ni se envía al servidor de chat.
func (c *ClienteChat) IniciarSesion(usuario, clave string) error {
	nombre, err := dominio.NormalizarUsuario(usuario)
	if err != nil {
		return &ErrorServidor{400, err.Error()}
	}
	if clave == "" || len(clave) > 128 {
		return ErrCredenciales
	}
	codigo, datos, err := c.llamarAPI(http.MethodPost, "/login", map[string]string{"username": nombre, "password": clave}, "")
	if err != nil {
		return err
	}
	switch codigo {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusUnprocessableEntity:
		return ErrCredenciales
	case http.StatusTooManyRequests:
		return &ErrorServidor{429, "demasiados intentos fallidos. Espere 5 minutos e intente de nuevo"}
	default:
		return ErrAuthNoDisponible
	}
	var r struct {
		Token string `json:"access_token"`
		Vence int    `json:"expires_in"`
	}
	if json.Unmarshal(datos, &r) != nil || r.Token == "" {
		return ErrAuthNoDisponible
	}
	c.mu.Lock()
	c.token, c.venceEn = r.Token, time.Now().Add(time.Duration(r.Vence)*time.Second)
	c.mu.Unlock()
	return nil
}

// Conectar abre la conexión WSS presentando el token y espera la bienvenida.
func (c *ClienteChat) Conectar() error {
	c.mu.Lock()
	token := c.token
	c.mu.Unlock()
	if token == "" {
		return ErrSinSesion
	}
	cab := http.Header{"Authorization": {"Bearer " + token}}
	conn, resp, err := c.marcador.Dial(c.servidorURL, cab)
	if err != nil {
		if resp != nil {
			cuerpo, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
			texto := strings.TrimSpace(string(cuerpo))
			switch resp.StatusCode {
			case http.StatusUnauthorized:
				return ErrSesionVencida
			case http.StatusServiceUnavailable, http.StatusTooManyRequests:
				return &ErrorServidor{resp.StatusCode, strings.TrimSuffix(texto, ".")}
			}
		}
		var neterr net.Error
		if errors.As(err, &neterr) || errors.Is(err, websocket.ErrBadHandshake) || strings.Contains(err.Error(), "connect") {
			return ErrServidorNoDisponible
		}
		return fmt.Errorf("no se pudo conectar: %w", err)
	}
	conn.SetReadDeadline(time.Now().Add(esperaRespuesta))
	var r protocolo.Respuesta
	if err := conn.ReadJSON(&r); err != nil || r.Accion != protocolo.AvisoBienvenida {
		conn.Close()
		return ErrServidorNoDisponible
	}
	conn.SetReadDeadline(time.Time{})
	var b protocolo.Bienvenida
	json.Unmarshal(r.Datos, &b)
	c.mu.Lock()
	c.conexion, c.perfil, c.saliendo = conn, b.Perfil, false
	c.mu.Unlock()
	go c.leer(conn)
	return nil
}

// leer recibe lo que envía el servidor: respuestas, mensajes nuevos y avisos.
func (c *ClienteChat) leer(conn *websocket.Conn) {
	for {
		var r protocolo.Respuesta
		if err := conn.ReadJSON(&r); err != nil {
			break
		}
		switch {
		case r.ID == 0 && r.Accion == protocolo.AvisoNuevoMensaje:
			var m protocolo.Mensaje
			if json.Unmarshal(r.Datos, &m) == nil {
				select {
				case c.mensajes <- m:
				default:
				}
			}
		case r.ID == 0 && r.Accion == protocolo.AvisoSesionCerrada && r.Codigo == 503:
			// El servidor se está reiniciando: la sesión sigue vigente y, al
			// cerrarse el socket, se intenta reconectar con el mismo token.
		case r.ID == 0 && r.Accion == protocolo.AvisoSesionCerrada:
			c.mu.Lock()
			c.saliendo = true
			if r.Codigo == 401 {
				c.token = ""
			}
			c.mu.Unlock()
			c.avisos <- Aviso{Tipo: protocolo.AvisoSesionCerrada, Mensaje: r.Error}
		default:
			c.mu.Lock()
			ch := c.pendientes[r.ID]
			delete(c.pendientes, r.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- r
			}
		}
	}
	conn.Close()
	c.mu.Lock()
	saliendo := c.saliendo
	if c.conexion == conn {
		c.conexion = nil
	}
	for id, ch := range c.pendientes {
		close(ch)
		delete(c.pendientes, id)
	}
	c.mu.Unlock()
	if !saliendo {
		c.avisos <- Aviso{Tipo: "desconectado", Mensaje: "Se perdió la conexión con el servidor."}
	}
}

// Reconectar intenta volver a conectar con el mismo token, hasta 5 veces con
// 5 s de pausa, sin pedir de nuevo la clave. progreso recibe cada intento.
func (c *ClienteChat) Reconectar(progreso func(intento, total int)) error {
	var err error
	for i := 1; i <= intentosReconexion; i++ {
		if progreso != nil {
			progreso(i, intentosReconexion)
		}
		if !c.SesionVigente() {
			return ErrSesionVencida
		}
		if err = c.Conectar(); err == nil {
			return nil
		}
		if errors.Is(err, ErrSesionVencida) {
			return err
		}
		time.Sleep(pausaReconexion)
	}
	return err
}

// enviarPeticion manda una petición y espera su respuesta.
func (c *ClienteChat) enviarPeticion(accion string, datos any) (protocolo.Respuesta, error) {
	c.mu.Lock()
	conn, token := c.conexion, c.token
	if conn == nil || token == "" {
		c.mu.Unlock()
		if token == "" {
			return protocolo.Respuesta{}, ErrSesionVencida
		}
		return protocolo.Respuesta{}, ErrServidorNoDisponible
	}
	c.siguiente++
	p := protocolo.Peticion{ID: c.siguiente, Accion: accion, Token: token}
	ch := make(chan protocolo.Respuesta, 1)
	c.pendientes[p.ID] = ch
	c.mu.Unlock()
	if datos != nil {
		b, err := json.Marshal(datos)
		if err != nil {
			return protocolo.Respuesta{}, err
		}
		p.Datos = b
	}
	c.escritura.Lock()
	conn.SetWriteDeadline(time.Now().Add(esperaRespuesta))
	err := conn.WriteJSON(p)
	c.escritura.Unlock()
	if err != nil {
		return protocolo.Respuesta{}, ErrServidorNoDisponible
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return protocolo.Respuesta{}, ErrServidorNoDisponible
		}
		if r.Codigo == 401 {
			c.mu.Lock()
			c.token, c.saliendo = "", true
			c.mu.Unlock()
			return r, ErrSesionVencida
		}
		if r.EsError() {
			return r, &ErrorServidor{r.Codigo, strings.TrimSuffix(r.Error, ".")}
		}
		return r, nil
	case <-time.After(esperaRespuesta):
		c.mu.Lock()
		delete(c.pendientes, p.ID)
		c.mu.Unlock()
		return protocolo.Respuesta{}, &ErrorServidor{504, "el servidor no respondió a tiempo. Intente de nuevo"}
	}
}

func pedir[T any](c *ClienteChat, accion string, datos any) (T, error) {
	var v T
	r, err := c.enviarPeticion(accion, datos)
	if err != nil {
		return v, err
	}
	if len(r.Datos) > 0 {
		if err := json.Unmarshal(r.Datos, &v); err != nil {
			return v, fmt.Errorf("respuesta no válida del servidor: %w", err)
		}
	}
	return v, nil
}

// EnviarMensaje publica un texto en un canal.
func (c *ClienteChat) EnviarMensaje(salaID int, texto string) (protocolo.Mensaje, error) {
	if err := protocolo.ValidarTexto(texto); err != nil {
		return protocolo.Mensaje{}, &ErrorServidor{400, err.Error()}
	}
	return pedir[protocolo.Mensaje](c, protocolo.AccionEnviarMensaje, protocolo.DatosEnviar{SalaID: salaID, Texto: texto})
}

// EnviarDirecto envía un mensaje directo a otro usuario.
func (c *ClienteChat) EnviarDirecto(destino, texto string) (protocolo.Mensaje, error) {
	if err := protocolo.ValidarTexto(texto); err != nil {
		return protocolo.Mensaje{}, &ErrorServidor{400, err.Error()}
	}
	return pedir[protocolo.Mensaje](c, protocolo.AccionEnviarDirecto, protocolo.DatosDirecto{Destino: destino, Texto: texto})
}

// RecibirMensajes devuelve el canal de mensajes nuevos.
func (c *ClienteChat) RecibirMensajes() <-chan protocolo.Mensaje { return c.mensajes }

// Avisos devuelve el canal de avisos (sesión cerrada, conexión perdida).
func (c *ClienteChat) Avisos() <-chan Aviso { return c.avisos }

// PedirHistorial pide los últimos mensajes de una sala.
func (c *ClienteChat) PedirHistorial(salaID, limite int) ([]protocolo.Mensaje, error) {
	return pedir[[]protocolo.Mensaje](c, protocolo.AccionHistorial, protocolo.DatosHistorial{SalaID: salaID, Limite: limite})
}

// ListarSalas devuelve los canales y chats del usuario.
func (c *ClienteChat) ListarSalas() ([]protocolo.SalaResumen, error) {
	return pedir[[]protocolo.SalaResumen](c, protocolo.AccionListarSalas, nil)
}

// VerConectados devuelve los usuarios conectados.
func (c *ClienteChat) VerConectados() ([]protocolo.Conectado, error) {
	return pedir[[]protocolo.Conectado](c, protocolo.AccionConectados, nil)
}

// CrearCanal crea un canal (solo supervisores).
func (c *ClienteChat) CrearCanal(nombre string) (protocolo.SalaResumen, error) {
	return pedir[protocolo.SalaResumen](c, protocolo.AccionCrearCanal, protocolo.DatosCrearCanal{Nombre: nombre})
}

// AgregarMiembro agrega un usuario a un canal (solo supervisores).
func (c *ClienteChat) AgregarMiembro(salaID int, usuario string) error {
	_, err := c.enviarPeticion(protocolo.AccionAgregarMiembro, protocolo.DatosMiembro{SalaID: salaID, Usuario: usuario})
	return err
}

// QuitarMiembro quita un usuario de un canal (solo supervisores).
func (c *ClienteChat) QuitarMiembro(salaID int, usuario string) error {
	_, err := c.enviarPeticion(protocolo.AccionQuitarMiembro, protocolo.DatosMiembro{SalaID: salaID, Usuario: usuario})
	return err
}

func errorAPI(codigo int, datos []byte, contexto string) error {
	var d struct {
		Detail any `json:"detail"`
	}
	json.Unmarshal(datos, &d)
	switch codigo {
	case http.StatusUnauthorized:
		return ErrSesionVencida
	case http.StatusForbidden:
		return &ErrorServidor{403, "no tiene permiso: esta operación es solo para TI"}
	case http.StatusNotFound:
		return &ErrorServidor{404, "la cuenta no existe en el servicio de autenticación"}
	case http.StatusConflict:
		return &ErrorServidor{409, contexto}
	case http.StatusUnprocessableEntity:
		return &ErrorServidor{422, "datos no válidos para el servicio de autenticación. Revise el formato"}
	}
	return &ErrorServidor{codigo, fmt.Sprintf("el servicio de autenticación respondió %d. Intente de nuevo", codigo)}
}

// CrearCuenta (TI) crea la cuenta en FastAPI con la clave que define TI y
// luego registra el perfil del chat (nombre y sede) en el servidor.
func (c *ClienteChat) CrearCuenta(usuario, nombre, clave, rol, area string, sedeID int) (protocolo.Perfil, error) {
	nombreUsuario, err := dominio.NormalizarUsuario(usuario)
	if err != nil {
		return protocolo.Perfil{}, &ErrorServidor{400, err.Error()}
	}
	switch {
	case strings.TrimSpace(nombre) == "":
		return protocolo.Perfil{}, &ErrorServidor{400, "escriba el nombre de la persona"}
	case len([]rune(clave)) < 12 || len([]rune(clave)) > 128:
		return protocolo.Perfil{}, &ErrorServidor{400, "la clave debe tener de 12 a 128 caracteres"}
	case !dominio.RolValido(rol):
		return protocolo.Perfil{}, &ErrorServidor{422, "el rol no es válido. Use empleado, supervisor o ti"}
	case !formatoArea.MatchString(area):
		return protocolo.Perfil{}, &ErrorServidor{400, "el área solo admite letras sin tilde, números, guion y guion bajo, por ejemplo Ventas"}
	case sedeID <= 0:
		return protocolo.Perfil{}, &ErrorServidor{400, "la sede no es válida. Escriba su número, por ejemplo 1 = Quito o 2 = Guayaquil"}
	}
	c.mu.Lock()
	token := c.token
	c.mu.Unlock()
	codigo, datos, err := c.llamarAPI(http.MethodPost, "/users",
		map[string]string{"username": nombreUsuario, "password": clave, "role": rol, "area": area}, token)
	if err != nil {
		return protocolo.Perfil{}, err
	}
	if codigo != http.StatusCreated {
		return protocolo.Perfil{}, errorAPI(codigo, datos, "ya existe una cuenta con ese usuario. Elija otro")
	}
	var creado struct {
		ID int `json:"id"`
	}
	if json.Unmarshal(datos, &creado) != nil || creado.ID <= 0 {
		return protocolo.Perfil{}, &ErrorServidor{502, "respuesta no válida del servicio de autenticación"}
	}
	return pedir[protocolo.Perfil](c, protocolo.AccionRegistrarPerfil, protocolo.Perfil{
		ID: creado.ID, Usuario: nombreUsuario, Nombre: nombre, Rol: rol, Area: area, SedeID: sedeID, Activo: true})
}

// RegistrarPerfil (TI) guarda o actualiza en el chat el perfil de una cuenta
// que ya existe en FastAPI (por ejemplo, la cuenta inicial de TI).
func (c *ClienteChat) RegistrarPerfil(p protocolo.Perfil) (protocolo.Perfil, error) {
	return pedir[protocolo.Perfil](c, protocolo.AccionRegistrarPerfil, p)
}

func (c *ClienteChat) actualizarEnFastAPI(usuario string, cambios map[string]any) error {
	perfil, err := pedir[protocolo.Perfil](c, protocolo.AccionBuscarPerfil, protocolo.DatosUsuario{Usuario: usuario})
	if err != nil {
		return err
	}
	c.mu.Lock()
	token := c.token
	c.mu.Unlock()
	codigo, datos, err := c.llamarAPI(http.MethodPatch, fmt.Sprintf("/users/%d", perfil.ID), cambios, token)
	if err != nil {
		return err
	}
	if codigo != http.StatusOK {
		return errorAPI(codigo, datos, "no se permite deshabilitar ni cambiar el rol de su propia cuenta de TI")
	}
	return nil
}

// DesactivarCuenta (TI) desactiva la cuenta en FastAPI (revoca sus sesiones) y
// avisa al servidor para cerrar sus conexiones. El historial se conserva.
func (c *ClienteChat) DesactivarCuenta(usuario string) error {
	if err := c.actualizarEnFastAPI(usuario, map[string]any{"active": false}); err != nil {
		return err
	}
	_, err := c.enviarPeticion(protocolo.AccionDesactivarCuenta, protocolo.DatosUsuario{Usuario: usuario})
	return err
}

// AsignarRol (TI) cambia el rol en FastAPI y en el perfil del chat.
func (c *ClienteChat) AsignarRol(usuario, rol string) error {
	if !dominio.RolValido(rol) {
		return &ErrorServidor{422, "el rol no es válido. Use empleado, supervisor o ti"}
	}
	if err := c.actualizarEnFastAPI(usuario, map[string]any{"role": rol}); err != nil {
		return err
	}
	_, err := c.enviarPeticion(protocolo.AccionAsignarRol, protocolo.DatosAsignarRol{Usuario: usuario, Rol: rol})
	return err
}

// VerEstadisticas (TI) pide el resumen agregado entre dos fechas.
func (c *ClienteChat) VerEstadisticas(desde, hasta string) (protocolo.ResumenUso, error) {
	return pedir[protocolo.ResumenUso](c, protocolo.AccionEstadisticas, protocolo.DatosEstadisticas{Desde: desde, Hasta: hasta})
}

// Desconectar cierra la sesión: avisa al servidor, revoca el token en FastAPI
// (POST /logout), cierra la conexión y borra el token de la memoria.
func (c *ClienteChat) Desconectar() (time.Duration, error) {
	var duracion time.Duration
	// Se marca la salida antes de pedir el cierre: así, cuando el servidor
	// cierre el socket, el cliente no lo toma como una caída ni reintenta.
	c.mu.Lock()
	c.saliendo = true
	c.mu.Unlock()
	if d, err := pedir[map[string]float64](c, protocolo.AccionCerrarSesion, nil); err == nil {
		duracion = time.Duration(d["duracion_min"] * float64(time.Minute))
	}
	c.mu.Lock()
	token, conn := c.token, c.conexion
	c.mu.Unlock()
	var errLogout error
	if token != "" {
		if codigo, _, err := c.llamarAPI(http.MethodPost, "/logout", nil, token); err != nil {
			errLogout = err
		} else if codigo != http.StatusNoContent && codigo != http.StatusUnauthorized {
			errLogout = fmt.Errorf("FastAPI respondió %d al cerrar la sesión", codigo)
		}
	}
	if conn != nil {
		conn.Close()
	}
	c.mu.Lock()
	c.token, c.conexion, c.perfil = "", nil, protocolo.Perfil{}
	c.mu.Unlock()
	return duracion, errLogout
}

// Perfil devuelve el perfil recibido en la bienvenida.
func (c *ClienteChat) Perfil() protocolo.Perfil {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.perfil
}

// VenceEn devuelve la hora de vencimiento de la sesión.
func (c *ClienteChat) VenceEn() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.venceEn
}

// Conectado indica si hay una conexión WSS abierta con el servidor.
func (c *ClienteChat) Conectado() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conexion != nil
}

// SesionVigente indica si hay token y no ha vencido.
func (c *ClienteChat) SesionVigente() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token != "" && time.Now().Before(c.venceEn)
}

// Token devuelve el token actual (solo para las pruebas automatizadas).
func (c *ClienteChat) Token() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token
}

// FijarToken reemplaza el token (solo para las pruebas automatizadas, por
// ejemplo CP-06 con un token alterado).
func (c *ClienteChat) FijarToken(t string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = t
	c.venceEn = time.Now().Add(15 * time.Minute)
}
