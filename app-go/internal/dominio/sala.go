package dominio

import (
	"errors"
	"regexp"
	"sort"
	"strings"
)

// Tipos de sala.
const (
	TipoCanal   = "canal"
	TipoDirecto = "directo"
)

// Errores de membresía.
var (
	ErrYaEsMiembro    = errors.New("el usuario ya es miembro de la sala")
	ErrNoEsMiembro    = errors.New("el usuario no es miembro de la sala")
	ErrCuentaInactiva = errors.New("la cuenta está desactivada")
)

var formatoCanal = regexp.MustCompile(`^[\p{L}0-9][\p{L}0-9 _-]{1,38}[\p{L}0-9]$`)

// Sala es un canal de un área o un chat directo entre dos personas.
type Sala struct {
	id       int
	nombre   string
	tipo     string
	area     string
	miembros map[int]bool
}

// NuevaSala crea una sala vacía; el ID lo asigna la base de datos.
func NuevaSala(id int, nombre, tipo, area string) *Sala {
	return &Sala{id: id, nombre: nombre, tipo: tipo, area: area, miembros: map[int]bool{}}
}

// ValidarNombreCanal revisa el nombre de un canal nuevo.
func ValidarNombreCanal(nombre string) (string, error) {
	nombre = strings.TrimSpace(nombre)
	if !formatoCanal.MatchString(nombre) {
		return "", errors.New("el nombre del canal debe tener de 3 a 40 letras, números, espacios, guiones o guiones bajos")
	}
	return nombre, nil
}

// ID devuelve el identificador de la sala.
func (s *Sala) ID() int { return s.id }

// AsignarID guarda el identificador que asignó la base de datos.
func (s *Sala) AsignarID(id int) { s.id = id }

// Nombre devuelve el nombre de la sala.
func (s *Sala) Nombre() string { return s.nombre }

// Tipo devuelve canal o directo.
func (s *Sala) Tipo() string { return s.tipo }

// Area devuelve el área del canal ("" en los directos).
func (s *Sala) Area() string { return s.area }

// AgregarMiembro añade un usuario activo que no sea miembro.
func (s *Sala) AgregarMiembro(u *Usuario) error {
	if !u.Activo() {
		return ErrCuentaInactiva
	}
	if s.miembros[u.ID()] {
		return ErrYaEsMiembro
	}
	s.miembros[u.ID()] = true
	return nil
}

// QuitarMiembro retira a un miembro.
func (s *Sala) QuitarMiembro(usuarioID int) error {
	if !s.miembros[usuarioID] {
		return ErrNoEsMiembro
	}
	delete(s.miembros, usuarioID)
	return nil
}

// EsMiembro indica si el usuario pertenece a la sala.
func (s *Sala) EsMiembro(usuarioID int) bool { return s.miembros[usuarioID] }

// CargarMiembro añade un ID leído de la base de datos sin validar.
func (s *Sala) CargarMiembro(usuarioID int) { s.miembros[usuarioID] = true }

// Miembros devuelve los IDs ordenados.
func (s *Sala) Miembros() []int {
	ids := make([]int, 0, len(s.miembros))
	for id := range s.miembros {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}
