package servidor

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"chatempresarial/internal/dominio"
	"chatempresarial/internal/protocolo"
	"chatempresarial/internal/sesion"
)

const (
	tamanoMaximoPeticion = 16 * 1024
	esperaLectura        = 70 * time.Second
	esperaEscritura      = 10 * time.Second
	intervaloPing        = 25 * time.Second
)

// Conexion es la conexión WSS de un cliente con su sesión y su perfil.
type Conexion struct {
	usuario     *dominio.Usuario
	socket      *websocket.Conn
	salida      chan protocolo.Respuesta
	sesion      sesion.Sesion
	token       string
	conectadoEn time.Time

	mu      sync.Mutex
	cerrada bool
	fin     chan struct{}
}

func nuevaConexion(socket *websocket.Conn, u *dominio.Usuario, s sesion.Sesion, token string) *Conexion {
	return &Conexion{usuario: u, socket: socket, salida: make(chan protocolo.Respuesta, 64), sesion: s,
		token: token, conectadoEn: time.Now(), fin: make(chan struct{})}
}

// Leer recibe las peticiones del cliente y las despacha hasta que la conexión
// se cierra. Devuelve el error que terminó la lectura.
func (c *Conexion) Leer(s *ServidorChat) error {
	c.socket.SetReadLimit(tamanoMaximoPeticion)
	c.socket.SetReadDeadline(time.Now().Add(esperaLectura))
	c.socket.SetPongHandler(func(string) error {
		return c.socket.SetReadDeadline(time.Now().Add(esperaLectura))
	})
	for {
		_, datos, err := c.socket.ReadMessage()
		if err != nil {
			return err
		}
		c.socket.SetReadDeadline(time.Now().Add(esperaLectura))
		recibido := time.Now()
		var p protocolo.Peticion
		if err := json.Unmarshal(datos, &p); err != nil {
			c.Enviar(protocolo.Respuesta{Codigo: 400, Error: "La petición no tiene un formato válido."})
			continue
		}
		r := s.despachar(c, p, recibido)
		r.ID, r.Accion = p.ID, p.Accion
		c.Enviar(r)
		if r.Codigo == 401 || (p.Accion == protocolo.AccionCerrarSesion && r.Codigo == 200) {
			c.Cerrar()
			return nil
		}
	}
}

// Escribir envía al cliente lo que llega por el canal de salida y mantiene
// viva la conexión con pings.
func (c *Conexion) Escribir() error {
	ping := time.NewTicker(intervaloPing)
	defer ping.Stop()
	for {
		select {
		case r := <-c.salida:
			c.socket.SetWriteDeadline(time.Now().Add(esperaEscritura))
			if err := c.socket.WriteJSON(r); err != nil {
				c.Cerrar()
				return err
			}
		case <-ping.C:
			c.socket.SetWriteDeadline(time.Now().Add(esperaEscritura))
			if err := c.socket.WriteMessage(websocket.PingMessage, nil); err != nil {
				c.Cerrar()
				return err
			}
		case <-c.fin:
			// Vacía lo pendiente (por ejemplo, el aviso de cierre) antes de salir.
			for {
				select {
				case r := <-c.salida:
					c.socket.SetWriteDeadline(time.Now().Add(esperaEscritura))
					if c.socket.WriteJSON(r) != nil {
						return nil
					}
				default:
					c.socket.WriteControl(websocket.CloseMessage,
						websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
					c.socket.Close()
					return nil
				}
			}
		}
	}
}

// ErrConexionCerrada indica que ya no se puede enviar por la conexión.
var ErrConexionCerrada = errors.New("la conexión está cerrada")

// Enviar pone una respuesta en la cola de salida. Si el cliente no lee y la
// cola se llena, se cierra la conexión para no bloquear al servidor.
func (c *Conexion) Enviar(r protocolo.Respuesta) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cerrada {
		return ErrConexionCerrada
	}
	select {
	case c.salida <- r:
		return nil
	default:
		c.cerrada = true
		close(c.fin)
		return errors.New("el cliente no recibe mensajes; se cerró la conexión")
	}
}

// SesionVigente indica si la sesión de la conexión no ha vencido.
func (c *Conexion) SesionVigente(ahora time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sesion.Vigente(ahora)
}

func (c *Conexion) actualizarSesion(s sesion.Sesion) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sesion = s
	c.usuario.ActualizarIdentidad(s.Rol, s.Area, true)
}

func (c *Conexion) leerSesion() (sesion.Sesion, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sesion, c.token
}

// Cerrar termina la conexión una sola vez; Escribir envía lo pendiente.
func (c *Conexion) Cerrar() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.cerrada {
		c.cerrada = true
		close(c.fin)
	}
	return nil
}
