// Package protocolo define el formato JSON común que viaja entre el cliente y el
// servidor por la conexión WSS.
package protocolo

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Límites de un mensaje: se aplican los dos a la vez (son unidades distintas).
const (
	MaxCaracteres = 2000
	MaxBytes      = 4096
)

// Acciones que el cliente puede pedir y avisos que envía el servidor.
const (
	AccionEnviarMensaje    = "enviar_mensaje"
	AccionEnviarDirecto    = "enviar_directo"
	AccionHistorial        = "historial"
	AccionListarSalas      = "listar_salas"
	AccionConectados       = "conectados"
	AccionCrearCanal       = "crear_canal"
	AccionAgregarMiembro   = "agregar_miembro"
	AccionQuitarMiembro    = "quitar_miembro"
	AccionRegistrarPerfil  = "registrar_perfil"
	AccionBuscarPerfil     = "buscar_perfil"
	AccionDesactivarCuenta = "desactivar_cuenta"
	AccionAsignarRol       = "asignar_rol"
	AccionEstadisticas     = "estadisticas"
	AccionCerrarSesion     = "cerrar_sesion"

	AvisoBienvenida    = "bienvenida"
	AvisoNuevoMensaje  = "nuevo_mensaje"
	AvisoSesionCerrada = "sesion_cerrada"
)

// Mensaje es un mensaje de chat guardado en la base de datos.
type Mensaje struct {
	ID          int       `json:"id"`
	SalaID      int       `json:"sala_id"`
	SalaNombre  string    `json:"sala_nombre,omitempty"`
	SalaTipo    string    `json:"sala_tipo,omitempty"`
	AutorID     int       `json:"autor_id"`
	Autor       string    `json:"autor,omitempty"`
	AutorNombre string    `json:"autor_nombre,omitempty"`
	Texto       string    `json:"texto"`
	SedeOrigen  string    `json:"sede_origen"`
	EnviadoEn   time.Time `json:"enviado_en"`
}

// ErrMensajeVacio y ErrMensajeLargo describen por qué un texto no es válido.
var (
	ErrMensajeVacio = errors.New("el mensaje está vacío. Escriba un texto")
	ErrMensajeLargo = errors.New("el mensaje es demasiado largo")
)

// ValidarTexto aplica las reglas de contenido a un texto antes de enviarlo.
func ValidarTexto(texto string) error {
	if strings.TrimSpace(texto) == "" {
		return ErrMensajeVacio
	}
	if !utf8.ValidString(texto) {
		return errors.New("el mensaje tiene caracteres no válidos")
	}
	if n := utf8.RuneCountInString(texto); n > MaxCaracteres {
		return fmt.Errorf("%w: tiene %d caracteres y el máximo es %d. Acórtelo", ErrMensajeLargo, n, MaxCaracteres)
	}
	if n := len(texto); n > MaxBytes {
		return fmt.Errorf("%w: ocupa %d bytes y el máximo es %d. Acórtelo", ErrMensajeLargo, n, MaxBytes)
	}
	return nil
}

// Validar comprueba el texto y la sala del mensaje.
func (m Mensaje) Validar() error {
	if m.SalaID <= 0 {
		return errors.New("la sala no es válida")
	}
	return ValidarTexto(m.Texto)
}

// Longitud devuelve el número de caracteres del texto (dato para Estadística).
func (m Mensaje) Longitud() int { return utf8.RuneCountInString(m.Texto) }

// Peticion es lo que envía el cliente. ID permite emparejar la respuesta.
type Peticion struct {
	ID     int             `json:"id"`
	Accion string          `json:"accion"`
	Token  string          `json:"token"`
	Datos  json.RawMessage `json:"datos,omitempty"`
}

// Validar revisa que la petición tenga acción y token.
func (p Peticion) Validar() error {
	if strings.TrimSpace(p.Accion) == "" {
		return errors.New("la petición no indica la acción")
	}
	if p.Token == "" {
		return errors.New("la petición no tiene sesión")
	}
	return nil
}

// Respuesta es lo que devuelve el servidor. Los avisos llevan ID 0.
type Respuesta struct {
	ID     int             `json:"id"`
	Accion string          `json:"accion"`
	Codigo int             `json:"codigo"`
	Error  string          `json:"error,omitempty"`
	Datos  json.RawMessage `json:"datos,omitempty"`
}

// EsError indica si la respuesta informa un fallo.
func (r Respuesta) EsError() bool { return r.Codigo >= 400 }

// ResumenUso es el resultado agregado de las estadísticas: no contiene datos
// de ninguna persona.
type ResumenUso struct {
	MensajesPorSede    map[string]int `json:"mensajes_por_sede"`
	MensajesPorHora    map[int]int    `json:"mensajes_por_hora"`
	LatenciaPromedioMs float64        `json:"latencia_promedio_ms"`
	MaxConectados      int            `json:"max_conectados"`
	DuracionSesionMin  float64        `json:"duracion_sesion_min"`
}

// Datos de cada acción.
type (
	DatosEnviar struct {
		SalaID int    `json:"sala_id"`
		Texto  string `json:"texto"`
	}
	DatosDirecto struct {
		Destino string `json:"destino"`
		Texto   string `json:"texto"`
	}
	DatosHistorial struct {
		SalaID int `json:"sala_id"`
		Limite int `json:"limite"`
	}
	DatosCrearCanal struct {
		Nombre string `json:"nombre"`
	}
	DatosMiembro struct {
		SalaID  int    `json:"sala_id"`
		Usuario string `json:"usuario"`
	}
	DatosUsuario struct {
		Usuario string `json:"usuario"`
	}
	DatosAsignarRol struct {
		Usuario string `json:"usuario"`
		Rol     string `json:"rol"`
	}
	DatosEstadisticas struct {
		Desde string `json:"desde"`
		Hasta string `json:"hasta"`
	}
)

// Perfil es la ficha de un usuario del chat. El ID es el de FastAPI.
type Perfil struct {
	ID      int    `json:"id"`
	Usuario string `json:"usuario"`
	Nombre  string `json:"nombre"`
	Rol     string `json:"rol"`
	Area    string `json:"area"`
	SedeID  int    `json:"sede_id"`
	Sede    string `json:"sede,omitempty"`
	Activo  bool   `json:"activo"`
}

// Bienvenida es el primer aviso tras aceptar la conexión.
type Bienvenida struct {
	Perfil  Perfil    `json:"perfil"`
	VenceEn time.Time `json:"vence_en"`
}

// SalaResumen describe una sala en la lista de salas.
type SalaResumen struct {
	ID     int    `json:"id"`
	Nombre string `json:"nombre"`
	Tipo   string `json:"tipo"`
	Area   string `json:"area,omitempty"`
}

// Conectado describe a un usuario conectado.
type Conectado struct {
	Usuario string `json:"usuario"`
	Nombre  string `json:"nombre"`
	Sede    string `json:"sede"`
}

// Fallo es un error de una operación con su código (400, 403, 404, 409...) y
// un mensaje que dice qué pasó y qué hacer.
type Fallo struct {
	Codigo  int
	Mensaje string
}

// NuevoFallo crea un Fallo.
func NuevoFallo(codigo int, mensaje string) *Fallo {
	return &Fallo{Codigo: codigo, Mensaje: mensaje}
}

func (f *Fallo) Error() string { return f.Mensaje }
