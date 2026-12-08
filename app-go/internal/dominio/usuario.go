package dominio

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Roles válidos: son los mismos valores que usa el servicio FastAPI.
const (
	RolEmpleado   = "empleado"
	RolSupervisor = "supervisor"
	RolTI         = "ti"
)

var formatoUsuario = regexp.MustCompile(`^[a-z0-9._-]{3,64}$`)

// ErrRolInvalido se devuelve cuando el rol no es empleado, supervisor o ti.
var ErrRolInvalido = errors.New("el rol no es válido: use empleado, supervisor o ti")

// Usuario es el perfil de un empleado en el chat. El ID es el de FastAPI;
// la contraseña nunca forma parte del perfil.
type Usuario struct {
	id      int
	usuario string
	nombre  string
	rol     string
	area    string
	activo  bool
	sede    *Sede
}

// NormalizarUsuario pasa a minúsculas y valida el nombre de usuario corporativo
// (por ejemplo, ana.perez), con las mismas reglas que FastAPI.
func NormalizarUsuario(u string) (string, error) {
	u = strings.ToLower(strings.TrimSpace(u))
	if !formatoUsuario.MatchString(u) {
		return "", errors.New("el usuario no es válido: use de 3 a 64 letras minúsculas, números, punto, guion o guion bajo, por ejemplo ana.perez")
	}
	return u, nil
}

// RolValido indica si el rol es uno de los tres admitidos.
func RolValido(rol string) bool {
	return rol == RolEmpleado || rol == RolSupervisor || rol == RolTI
}

// NuevoUsuario crea un perfil validando sus datos.
func NuevoUsuario(id int, usuario, nombre, rol, area string, activo bool, sede *Sede) (*Usuario, error) {
	if id <= 0 {
		return nil, errors.New("el ID del usuario no es válido")
	}
	u, err := NormalizarUsuario(usuario)
	if err != nil {
		return nil, err
	}
	if !RolValido(rol) {
		return nil, ErrRolInvalido
	}
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		nombre = u
	}
	if len([]rune(nombre)) > 80 {
		return nil, errors.New("el nombre supera 80 caracteres")
	}
	return &Usuario{id: id, usuario: u, nombre: nombre, rol: rol, area: strings.TrimSpace(area), activo: activo, sede: sede}, nil
}

// ID devuelve el identificador estable (el de FastAPI).
func (u *Usuario) ID() int { return u.id }

// Usuario devuelve el nombre de usuario corporativo.
func (u *Usuario) Usuario() string { return u.usuario }

// Nombre devuelve el nombre visible.
func (u *Usuario) Nombre() string { return u.nombre }

// Rol devuelve el rol actual.
func (u *Usuario) Rol() string { return u.rol }

// Area devuelve el área de trabajo.
func (u *Usuario) Area() string { return u.area }

// EsTI indica si el usuario es administrador de TI.
func (u *Usuario) EsTI() bool { return u.rol == RolTI }

// EsSupervisor indica si el usuario es supervisor de área.
func (u *Usuario) EsSupervisor() bool { return u.rol == RolSupervisor }

// Activo indica si la cuenta está activa.
func (u *Usuario) Activo() bool { return u.activo }

// Desactivar marca la cuenta como inactiva.
func (u *Usuario) Desactivar() { u.activo = false }

// CambiarRol asigna un rol válido.
func (u *Usuario) CambiarRol(rol string) error {
	if !RolValido(rol) {
		return ErrRolInvalido
	}
	u.rol = rol
	return nil
}

// ActualizarIdentidad copia el rol, el área y el estado vigentes que informa
// FastAPI, que es la autoridad de las cuentas.
func (u *Usuario) ActualizarIdentidad(rol, area string, activo bool) error {
	if err := u.CambiarRol(rol); err != nil {
		return err
	}
	u.area = area
	u.activo = activo
	return nil
}

// Sede devuelve la sede del usuario (puede ser nil).
func (u *Usuario) Sede() *Sede { return u.sede }

// String devuelve una descripción breve para la consola y los registros.
func (u *Usuario) String() string {
	return fmt.Sprintf("%s (%s)", u.nombre, u.usuario)
}
