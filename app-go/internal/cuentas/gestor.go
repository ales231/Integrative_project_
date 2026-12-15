// Package cuentas reúne las operaciones del administrador de TI sobre los
// perfiles del chat y las estadísticas. Las cuentas, contraseñas y roles los
// administra FastAPI: el cliente de TI llama primero a FastAPI y luego avisa al
// chat para que actualice el perfil (nombre, sede, rol y estado).
package cuentas

import (
	"context"
	"errors"
	"time"

	"chatempresarial/internal/almacen"
	"chatempresarial/internal/dominio"
	"chatempresarial/internal/protocolo"
)

// GestorCuentas aplica las reglas de las operaciones de TI.
type GestorCuentas struct {
	repo almacen.Repositorio
}

// NuevoGestorCuentas crea el gestor.
func NuevoGestorCuentas(repo almacen.Repositorio) *GestorCuentas {
	return &GestorCuentas{repo: repo}
}

var errSoloTI = protocolo.NuevoFallo(403, "No tiene permiso: esta operación es solo para el administrador de TI.")

func exigirTI(admin *dominio.Usuario) error {
	if admin == nil || !admin.EsTI() {
		return errSoloTI
	}
	return nil
}

// AProtocolo convierte un perfil del dominio al formato que viaja al cliente.
func AProtocolo(u *dominio.Usuario) protocolo.Perfil {
	p := protocolo.Perfil{ID: u.ID(), Usuario: u.Usuario(), Nombre: u.Nombre(), Rol: u.Rol(), Area: u.Area(),
		Activo: u.Activo(), Sede: u.Sede().Nombre()}
	if u.Sede() != nil {
		p.SedeID = u.Sede().ID()
	}
	return p
}

// RegistrarPerfil guarda el perfil del chat de una cuenta que TI ya creó en
// FastAPI (el ID es el que devolvió FastAPI).
func (g *GestorCuentas) RegistrarPerfil(ctx context.Context, admin *dominio.Usuario, datos protocolo.Perfil) (protocolo.Perfil, error) {
	if err := exigirTI(admin); err != nil {
		return protocolo.Perfil{}, err
	}
	sede, err := g.repo.BuscarSede(ctx, datos.SedeID)
	if errors.Is(err, almacen.ErrNoEncontrado) {
		return protocolo.Perfil{}, protocolo.NuevoFallo(400, "La sede no existe. Revise el número de la sede (1 = Quito, 2 = Guayaquil).")
	} else if err != nil {
		return protocolo.Perfil{}, err
	}
	u, err := dominio.NuevoUsuario(datos.ID, datos.Usuario, datos.Nombre, datos.Rol, datos.Area, true, sede)
	if err != nil {
		return protocolo.Perfil{}, protocolo.NuevoFallo(400, err.Error())
	}
	if otro, err := g.repo.BuscarUsuario(ctx, u.Usuario()); err == nil && otro.ID() != u.ID() {
		return protocolo.Perfil{}, protocolo.NuevoFallo(409, "Ya existe otro perfil con ese usuario. Revise el nombre de usuario.")
	} else if err != nil && !errors.Is(err, almacen.ErrNoEncontrado) {
		return protocolo.Perfil{}, err
	}
	if err := g.repo.GuardarUsuario(ctx, u); err != nil {
		return protocolo.Perfil{}, err
	}
	return AProtocolo(u), nil
}

func (g *GestorCuentas) buscar(ctx context.Context, usuario string) (*dominio.Usuario, error) {
	nombre, err := dominio.NormalizarUsuario(usuario)
	if err != nil {
		return nil, protocolo.NuevoFallo(400, err.Error())
	}
	u, err := g.repo.BuscarUsuario(ctx, nombre)
	if errors.Is(err, almacen.ErrNoEncontrado) {
		return nil, protocolo.NuevoFallo(404, "El usuario no existe. Revise el nombre de usuario.")
	}
	return u, err
}

// BuscarPerfil devuelve el perfil (con su ID de FastAPI) para que el cliente de
// TI pueda llamar a PATCH /users/{id}.
func (g *GestorCuentas) BuscarPerfil(ctx context.Context, admin *dominio.Usuario, usuario string) (protocolo.Perfil, error) {
	if err := exigirTI(admin); err != nil {
		return protocolo.Perfil{}, err
	}
	u, err := g.buscar(ctx, usuario)
	if err != nil {
		return protocolo.Perfil{}, err
	}
	return AProtocolo(u), nil
}

// DesactivarCuenta marca el perfil como inactivo; su historial se conserva.
// Devuelve el ID para que el servidor cierre sus conexiones.
func (g *GestorCuentas) DesactivarCuenta(ctx context.Context, admin *dominio.Usuario, usuario string) (int, error) {
	if err := exigirTI(admin); err != nil {
		return 0, err
	}
	u, err := g.buscar(ctx, usuario)
	if err != nil {
		return 0, err
	}
	if u.ID() == admin.ID() {
		return 0, protocolo.NuevoFallo(409, "No puede desactivar su propia cuenta de TI.")
	}
	u.Desactivar()
	return u.ID(), g.repo.GuardarUsuario(ctx, u)
}

// AsignarRol actualiza el rol guardado en el perfil. Devuelve el ID para que el
// servidor cierre sus conexiones: tras un cambio de rol se requiere nuevo login.
func (g *GestorCuentas) AsignarRol(ctx context.Context, admin *dominio.Usuario, usuario, rol string) (int, error) {
	if err := exigirTI(admin); err != nil {
		return 0, err
	}
	if !dominio.RolValido(rol) {
		return 0, protocolo.NuevoFallo(422, "El rol no es válido. Use empleado, supervisor o ti.")
	}
	u, err := g.buscar(ctx, usuario)
	if err != nil {
		return 0, err
	}
	if err := u.CambiarRol(rol); err != nil {
		return 0, protocolo.NuevoFallo(400, err.Error())
	}
	return u.ID(), g.repo.GuardarUsuario(ctx, u)
}

// ConsultarEstadisticas devuelve el resumen agregado entre dos fechas
// (AAAA-MM-DD, ambas incluidas).
func (g *GestorCuentas) ConsultarEstadisticas(ctx context.Context, admin *dominio.Usuario, desde, hasta string) (protocolo.ResumenUso, error) {
	if err := exigirTI(admin); err != nil {
		return protocolo.ResumenUso{}, err
	}
	zona, err := time.LoadLocation("America/Guayaquil")
	if err != nil {
		zona = time.FixedZone("ECT", -5*3600)
	}
	d, err1 := time.ParseInLocation("2006-01-02", desde, zona)
	h, err2 := time.ParseInLocation("2006-01-02", hasta, zona)
	if err1 != nil || err2 != nil {
		return protocolo.ResumenUso{}, protocolo.NuevoFallo(400, "Fecha no válida. Use el formato AAAA-MM-DD, por ejemplo 2026-12-01.")
	}
	if h.Before(d) {
		return protocolo.ResumenUso{}, protocolo.NuevoFallo(400, "La fecha final es anterior a la inicial. Revise el periodo.")
	}
	return g.repo.ResumenUso(ctx, d, h.AddDate(0, 0, 1))
}
