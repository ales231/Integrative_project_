package dominio

import (
	"errors"
	"strings"
	"testing"
)

func TestNuevoUsuario(t *testing.T) {
	quito := NuevaSede(1, "Quito", "Quito")
	u, err := NuevoUsuario(3, "  Ana.Perez ", "Ana Pérez", RolSupervisor, "Ventas", true, quito)
	if err != nil {
		t.Fatal(err)
	}
	if u.Usuario() != "ana.perez" || !u.EsSupervisor() || u.EsTI() || u.Sede().Nombre() != "Quito" {
		t.Fatalf("perfil inesperado: %v", u)
	}
	invalidos := []struct {
		id      int
		usuario string
		rol     string
	}{
		{0, "ana.perez", RolEmpleado},
		{1, "ana perez", RolEmpleado},
		{1, "ana@empresa.test", RolEmpleado},
		{1, "ab", RolEmpleado},
		{1, "ana.perez", "jefe"},
	}
	for _, k := range invalidos {
		if _, err := NuevoUsuario(k.id, k.usuario, "", k.rol, "Ventas", true, nil); err == nil {
			t.Errorf("aceptó %+v", k)
		}
	}
	if _, err := NuevoUsuario(1, "ana.perez", strings.Repeat("n", 81), RolEmpleado, "", true, nil); err == nil {
		t.Error("aceptó un nombre de 81 caracteres")
	}
	var sinSede *Sede
	if sinSede.Nombre() != "sin sede" {
		t.Error("una sede nula debe mostrarse como «sin sede»")
	}
}

func TestCambiarRolYDesactivar(t *testing.T) {
	u, _ := NuevoUsuario(4, "jorge.mora", "Jorge Mora", RolEmpleado, "Ventas", true, nil)
	if err := u.CambiarRol("jefe"); !errors.Is(err, ErrRolInvalido) || u.Rol() != RolEmpleado {
		t.Fatal("un rol inválido no debe cambiar el rol")
	}
	if err := u.CambiarRol(RolSupervisor); err != nil || !u.EsSupervisor() {
		t.Fatal("no cambió el rol")
	}
	u.Desactivar()
	if u.Activo() {
		t.Fatal("sigue activo")
	}
	if err := u.ActualizarIdentidad(RolTI, "TI", true); err != nil || !u.EsTI() || u.Area() != "TI" || !u.Activo() {
		t.Fatal("ActualizarIdentidad no aplicó los datos de FastAPI")
	}
}

func TestSalaMiembros(t *testing.T) {
	s := NuevaSala(0, "Ventas", TipoCanal, "Ventas")
	a, _ := NuevoUsuario(1, "ana.perez", "", RolSupervisor, "Ventas", true, nil)
	b, _ := NuevoUsuario(2, "pedro.gomez", "", RolEmpleado, "Ventas", false, nil)
	if err := s.AgregarMiembro(a); err != nil {
		t.Fatal(err)
	}
	if err := s.AgregarMiembro(a); !errors.Is(err, ErrYaEsMiembro) {
		t.Errorf("duplicado: %v", err)
	}
	if err := s.AgregarMiembro(b); !errors.Is(err, ErrCuentaInactiva) {
		t.Errorf("inactiva: %v", err)
	}
	if err := s.QuitarMiembro(2); !errors.Is(err, ErrNoEsMiembro) {
		t.Errorf("no miembro: %v", err)
	}
	if !s.EsMiembro(1) || len(s.Miembros()) != 1 {
		t.Fatal("membresía incorrecta")
	}
	if err := s.QuitarMiembro(1); err != nil || s.EsMiembro(1) {
		t.Fatal("no quitó al miembro")
	}
	s.AsignarID(9)
	if s.ID() != 9 || s.Tipo() != TipoCanal || s.Area() != "Ventas" || s.Nombre() != "Ventas" {
		t.Fatal("datos de la sala")
	}
}

func TestValidarNombreCanal(t *testing.T) {
	for _, bueno := range []string{"Ventas", "Soporte-GYE", " Equipo_2 "} {
		if _, err := ValidarNombreCanal(bueno); err != nil {
			t.Errorf("%q: %v", bueno, err)
		}
	}
	for _, malo := range []string{"", "ab", strings.Repeat("c", 41), "canal<script>"} {
		if _, err := ValidarNombreCanal(malo); err == nil {
			t.Errorf("aceptó %q", malo)
		}
	}
}
