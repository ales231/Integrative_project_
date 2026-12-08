// Package servidor contiene los manejadores WebSocket y el servicio de chat:
// conexiones, despacho de peticiones, mensajes, salas y métricas.
package servidor

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"chatempresarial/internal/almacen"
	"chatempresarial/internal/cuentas"
	"chatempresarial/internal/dominio"
	"chatempresarial/internal/protocolo"
	"chatempresarial/internal/sesion"
)

// Límites del chat (requisitos de Seguridad, control C-07).
const (
	MaxConexionesPorCuenta = 5
	MaxMensajesPorMinuto   = 30
	IntervaloRevision      = 30 * time.Second
	esperaOperacion        = 8 * time.Second
)

// ServidorChat recibe, guarda y reenvía los mensajes.
type ServidorChat struct {
	direccion    string
	conexiones   map[int]map[*Conexion]bool
	repo         almacen.Repositorio
	cuentas      *cuentas.GestorCuentas
	auth         sesion.Autenticador
	mu           sync.Mutex
	limite       *limitador
	actualizador websocket.Upgrader
	registro     *log.Logger
	ahora        func() time.Time
}

// NuevoServidor crea el servidor con sus dependencias.
func NuevoServidor(direccion string, repo almacen.Repositorio, gestor *cuentas.GestorCuentas, auth sesion.Autenticador, registro *log.Logger) *ServidorChat {
	if registro == nil {
		registro = log.Default()
	}
	return &ServidorChat{
		direccion: direccion, conexiones: map[int]map[*Conexion]bool{}, repo: repo, cuentas: gestor, auth: auth,
		limite:       nuevoLimitador(MaxMensajesPorMinuto, time.Minute),
		actualizador: websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }},
		registro:     registro, ahora: time.Now,
	}
}

// Handler devuelve el manejador HTTP con la ruta /chat (y /salud para sondas).
func (s *ServidorChat) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/chat", s.ManejarConexion)
	mux.HandleFunc("/salud", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	return mux
}

// Iniciar escucha conexiones WSS (WebSocket sobre TLS) hasta que ctx termina.
func (s *ServidorChat) Iniciar(ctx context.Context, certificado tls.Certificate) error {
	oyente, err := net.Listen("tcp", s.direccion)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificado}, MinVersion: tls.VersionTLS12}}
	go s.revisarSesiones(ctx)
	go func() {
		<-ctx.Done()
		s.cerrarTodas("El servidor se está deteniendo. El cliente intentará reconectarse.")
		apagar, cancelar := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancelar()
		srv.Shutdown(apagar)
	}()
	s.registro.Printf("servidor de chat escuchando en wss://%s/chat", oyente.Addr())
	if err := srv.ServeTLS(oyente, "", ""); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func tokenDeCabecera(r *http.Request) string {
	cab := r.Header.Get("Authorization")
	if len(cab) > 7 && strings.EqualFold(cab[:7], "Bearer ") {
		return strings.TrimSpace(cab[7:])
	}
	return ""
}

func ipRemota(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ManejarConexion valida el token antes de aceptar la conexión WSS, carga el
// perfil y atiende las peticiones del cliente.
func (s *ServidorChat) ManejarConexion(w http.ResponseWriter, r *http.Request) {
	token := tokenDeCabecera(r)
	if token == "" {
		http.Error(w, "Inicie sesión antes de conectarse.", http.StatusUnauthorized)
		return
	}
	ctx, cancelar := context.WithTimeout(r.Context(), esperaOperacion)
	defer cancelar()
	ses, err := s.auth.ValidarToken(ctx, token)
	if err != nil {
		if errors.Is(err, sesion.ErrAutenticacionNoDisponible) {
			http.Error(w, "Autenticación no disponible. Intente en unos minutos.", http.StatusServiceUnavailable)
		} else {
			http.Error(w, "Su sesión no es válida o venció. Inicie sesión de nuevo.", http.StatusUnauthorized)
		}
		s.registro.Printf("conexión rechazada desde %s: %v", ipRemota(r), err)
		return
	}
	usuario, err := s.cargarPerfil(ctx, ses)
	if err != nil {
		http.Error(w, "La base de datos no está disponible. Intente en unos minutos.", http.StatusServiceUnavailable)
		s.registro.Printf("perfil de %s no disponible: %v", ses.Usuario, err)
		return
	}
	if s.contarConexiones(ses.UsuarioID) >= MaxConexionesPorCuenta {
		http.Error(w, "Ya tiene 5 conexiones abiertas. Cierre alguna e intente de nuevo.", http.StatusTooManyRequests)
		return
	}
	socket, err := s.actualizador.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := nuevaConexion(socket, usuario, ses, token)
	total := s.registrar(c)
	s.registro.Printf("conectado %s desde %s (%d conexiones)", usuario.Usuario(), ipRemota(r), total)
	s.registrarMetrica("conectados", float64(s.contarUsuarios()), usuario.Sede().Nombre())
	go c.Escribir()
	bienvenida, _ := json.Marshal(protocolo.Bienvenida{Perfil: cuentas.AProtocolo(usuario), VenceEn: ses.VenceEn})
	c.Enviar(protocolo.Respuesta{Accion: protocolo.AvisoBienvenida, Codigo: 200, Datos: bienvenida})
	c.Leer(s)
	c.Cerrar()
	s.quitar(c)
	minutos := s.ahora().Sub(c.conectadoEn).Minutes()
	s.registrarMetrica("duracion_sesion_min", minutos, usuario.Sede().Nombre())
	s.registrarMetrica("conectados", float64(s.contarUsuarios()), usuario.Sede().Nombre())
	s.registro.Printf("desconectado %s", usuario.Usuario())
}

// cargarPerfil busca el perfil del chat y lo sincroniza con el rol, el área y
// el estado vigentes de FastAPI. Si no existe, crea uno mínimo.
func (s *ServidorChat) cargarPerfil(ctx context.Context, ses sesion.Sesion) (*dominio.Usuario, error) {
	u, err := s.repo.BuscarUsuarioPorID(ctx, ses.UsuarioID)
	if errors.Is(err, almacen.ErrNoEncontrado) {
		u, err = dominio.NuevoUsuario(ses.UsuarioID, ses.Usuario, ses.Usuario, ses.Rol, ses.Area, true, nil)
		if err != nil {
			return nil, err
		}
		return u, s.repo.GuardarUsuario(ctx, u)
	}
	if err != nil {
		return nil, err
	}
	if u.Rol() != ses.Rol || u.Area() != ses.Area || !u.Activo() {
		if err := u.ActualizarIdentidad(ses.Rol, ses.Area, true); err != nil {
			return nil, err
		}
		if err := s.repo.GuardarUsuario(ctx, u); err != nil {
			return nil, err
		}
	}
	return u, nil
}

func (s *ServidorChat) registrar(c *Conexion) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := c.usuario.ID()
	if s.conexiones[id] == nil {
		s.conexiones[id] = map[*Conexion]bool{}
	}
	s.conexiones[id][c] = true
	return len(s.conexiones[id])
}

func (s *ServidorChat) quitar(c *Conexion) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := c.usuario.ID()
	delete(s.conexiones[id], c)
	if len(s.conexiones[id]) == 0 {
		delete(s.conexiones, id)
	}
}

func (s *ServidorChat) contarConexiones(usuarioID int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conexiones[usuarioID])
}

func (s *ServidorChat) contarUsuarios() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conexiones)
}

func (s *ServidorChat) todas() []*Conexion {
	s.mu.Lock()
	defer s.mu.Unlock()
	var lista []*Conexion
	for _, grupo := range s.conexiones {
		for c := range grupo {
			lista = append(lista, c)
		}
	}
	return lista
}

func avisoCierre(motivo string) protocolo.Respuesta {
	return protocolo.Respuesta{Accion: protocolo.AvisoSesionCerrada, Codigo: 401, Error: motivo}
}

// CerrarConexion cierra todas las conexiones de un usuario con un aviso.
func (s *ServidorChat) CerrarConexion(usuarioID int, motivo string) error {
	s.mu.Lock()
	var lista []*Conexion
	for c := range s.conexiones[usuarioID] {
		lista = append(lista, c)
	}
	s.mu.Unlock()
	for _, c := range lista {
		c.Enviar(avisoCierre(motivo))
		c.Cerrar()
	}
	return nil
}

func (s *ServidorChat) cerrarTodas(motivo string) {
	for _, c := range s.todas() {
		c.Enviar(protocolo.Respuesta{Accion: protocolo.AvisoSesionCerrada, Codigo: 503, Error: motivo})
		c.Cerrar()
	}
}

// revisarSesiones valida cada 30 s las conexiones, aunque no tengan tráfico,
// y cierra las vencidas o revocadas (así se cierran antes de 60 s).
func (s *ServidorChat) revisarSesiones(ctx context.Context) {
	t := time.NewTicker(IntervaloRevision)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.RevisarAhora(ctx)
		}
	}
}

// RevisarAhora hace una ronda de revisión de sesiones (la usa revisarSesiones
// y las pruebas).
func (s *ServidorChat) RevisarAhora(ctx context.Context) {
	for _, c := range s.todas() {
		if !c.SesionVigente(s.ahora()) {
			c.Enviar(avisoCierre("Su sesión venció. Inicie sesión de nuevo."))
			c.Cerrar()
			continue
		}
		_, token := c.leerSesion()
		vctx, cancelar := context.WithTimeout(ctx, esperaOperacion)
		ses, err := s.auth.ValidarToken(vctx, token)
		cancelar()
		// Ante cualquier error de validación se cierra: nunca se mantiene una
		// conexión que no se pudo validar (tampoco si FastAPI no responde).
		switch {
		case err == nil:
			c.actualizarSesion(ses)
		case errors.Is(err, sesion.ErrAutenticacionNoDisponible):
			c.Enviar(avisoCierre("No se pudo validar su sesión porque el servicio de autenticación no responde. Inicie sesión de nuevo en unos minutos."))
			c.Cerrar()
		default:
			c.Enviar(avisoCierre("Su sesión fue cerrada o su cuenta cambió. Inicie sesión de nuevo."))
			c.Cerrar()
		}
	}
}

// Difundir entrega el mensaje a los miembros conectados de la sala.
func (s *ServidorChat) Difundir(m protocolo.Mensaje, sala *dominio.Sala) error {
	datos, err := json.Marshal(m)
	if err != nil {
		return err
	}
	aviso := protocolo.Respuesta{Accion: protocolo.AvisoNuevoMensaje, Codigo: 200, Datos: datos}
	s.mu.Lock()
	var destino []*Conexion
	for _, uid := range sala.Miembros() {
		for c := range s.conexiones[uid] {
			destino = append(destino, c)
		}
	}
	s.mu.Unlock()
	for _, c := range destino {
		c.Enviar(aviso)
	}
	return nil
}

// UsuariosConectados devuelve los usuarios con al menos una conexión.
func (s *ServidorChat) UsuariosConectados() []*dominio.Usuario {
	s.mu.Lock()
	defer s.mu.Unlock()
	var lista []*dominio.Usuario
	for _, grupo := range s.conexiones {
		for c := range grupo {
			lista = append(lista, c.usuario)
			break
		}
	}
	return lista
}

// registrarMetrica guarda un evento para Estadística, sin datos personales.
func (s *ServidorChat) registrarMetrica(evento string, valor float64, sede string) error {
	ctx, cancelar := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelar()
	err := s.repo.GuardarMetrica(ctx, evento, valor, sede)
	if err != nil {
		s.registro.Printf("no se pudo registrar la métrica %s: %v", evento, err)
	}
	return err
}
