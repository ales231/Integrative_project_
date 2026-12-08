package protocolo

import (
	"errors"
	"strings"
	"testing"
)

func TestValidarTexto(t *testing.T) {
	casos := []struct {
		texto string
		ok    bool
	}{
		{"Hola equipo", true},
		{strings.Repeat("a", MaxCaracteres), true},
		{"", false},
		{"   \n\t", false},
		{strings.Repeat("a", MaxCaracteres+1), false},
		{strings.Repeat("😀", 1500), false}, // 1500 caracteres pero 6000 bytes
		{string([]byte{0xff, 0xfe}), false},
	}
	for _, k := range casos {
		err := ValidarTexto(k.texto)
		if (err == nil) != k.ok {
			t.Errorf("%.20q: error = %v", k.texto, err)
		}
	}
	if !errors.Is(ValidarTexto(""), ErrMensajeVacio) {
		t.Error("el vacío debe dar ErrMensajeVacio")
	}
}

func TestMensajeYPeticion(t *testing.T) {
	m := Mensaje{SalaID: 0, Texto: "hola"}
	if m.Validar() == nil {
		t.Error("sala 0 aceptada")
	}
	m.SalaID = 1
	if m.Validar() != nil || m.Longitud() != 4 {
		t.Error("mensaje válido rechazado")
	}
	if (Peticion{Accion: "historial"}).Validar() == nil {
		t.Error("petición sin token aceptada")
	}
	if (Peticion{Token: "x"}).Validar() == nil {
		t.Error("petición sin acción aceptada")
	}
	if (Peticion{Accion: "historial", Token: "x"}).Validar() != nil {
		t.Error("petición válida rechazada")
	}
	f := NuevoFallo(403, "No tiene permiso.")
	if f.Error() != "No tiene permiso." || !(Respuesta{Codigo: f.Codigo}).EsError() || (Respuesta{Codigo: 200}).EsError() {
		t.Error("Fallo o EsError incorrectos")
	}
}
