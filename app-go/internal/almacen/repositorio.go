// Package almacen guarda y lee usuarios, salas, mensajes y métricas.
package almacen

import (
	"context"
	"errors"
	"time"

	"chatempresarial/internal/dominio"
	"chatempresarial/internal/protocolo"
)

// Errores comunes de las implementaciones.
var (
	ErrNoEncontrado = errors.New("no encontrado")
	ErrDuplicado    = errors.New("ya existe")
	ErrNoDisponible = errors.New("la base de datos no está disponible")
)

// Repositorio es la interfaz de acceso a datos. La implementa
// RepositorioPostgres; RepositorioMemoria se usa en las pruebas unitarias.
type Repositorio interface {
	GuardarMensaje(ctx context.Context, m *protocolo.Mensaje) error
	HistorialSala(ctx context.Context, salaID, limite int) ([]protocolo.Mensaje, error)
	BuscarUsuario(ctx context.Context, usuario string) (*dominio.Usuario, error)
	BuscarUsuarioPorID(ctx context.Context, id int) (*dominio.Usuario, error)
	GuardarUsuario(ctx context.Context, u *dominio.Usuario) error
	BuscarSede(ctx context.Context, id int) (*dominio.Sede, error)
	GuardarSala(ctx context.Context, s *dominio.Sala) error
	BuscarSala(ctx context.Context, id int) (*dominio.Sala, error)
	BuscarSalaPorNombre(ctx context.Context, nombre string) (*dominio.Sala, error)
	SalasDeUsuario(ctx context.Context, usuarioID int) ([]*dominio.Sala, error)
	GuardarMetrica(ctx context.Context, evento string, valor float64, sede string) error
	ResumenUso(ctx context.Context, desde, hasta time.Time) (protocolo.ResumenUso, error)
	Cerrar() error
}
