// Package dominio contiene las entidades y reglas de negocio: roles, membresía
// de salas, cuentas activas y sedes.
package dominio

// Sede es una ubicación de la empresa (Quito o Guayaquil).
type Sede struct {
	id     int
	nombre string
	ciudad string
}

// NuevaSede crea una sede.
func NuevaSede(id int, nombre, ciudad string) *Sede {
	return &Sede{id: id, nombre: nombre, ciudad: ciudad}
}

// ID devuelve el identificador de la sede.
func (s *Sede) ID() int { return s.id }

// Nombre devuelve el nombre de la sede; "sin sede" si no hay sede.
func (s *Sede) Nombre() string {
	if s == nil {
		return "sin sede"
	}
	return s.nombre
}

// Ciudad devuelve la ciudad de la sede.
func (s *Sede) Ciudad() string { return s.ciudad }
