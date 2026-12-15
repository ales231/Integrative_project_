// Package sesion valida las sesiones con el servicio de autenticación FastAPI.
// La aplicación Go nunca recibe ni guarda contraseñas: solo trabaja con tokens.
package sesion

import (
	"context"
	"errors"
	"time"
)

// Errores de validación. Cualquiera de los dos obliga a denegar la operación.
var (
	ErrSesionInvalida            = errors.New("sesión no válida o vencida")
	ErrAutenticacionNoDisponible = errors.New("el servicio de autenticación no responde")
)

// Sesion son los datos vigentes de la persona que presentó el token.
type Sesion struct {
	UsuarioID int
	Usuario   string
	Rol       string
	Area      string
	VenceEn   time.Time
}

// Vigente indica si la sesión no ha vencido en el instante dado.
func (s Sesion) Vigente(ahora time.Time) bool {
	return s.UsuarioID > 0 && ahora.Before(s.VenceEn)
}

// Autenticador valida un token. Lo implementa ClienteAuth; las pruebas usan
// una versión falsa.
type Autenticador interface {
	ValidarToken(ctx context.Context, token string) (Sesion, error)
}
