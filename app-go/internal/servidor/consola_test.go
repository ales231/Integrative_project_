package servidor

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"chatempresarial/internal/cliente"
)

// consola ejecuta el cliente de consola con un guion de entradas y devuelve
// lo que mostró la pantalla.
func (e *entorno) consola(guion ...string) string {
	e.t.Helper()
	var salida bytes.Buffer
	c := cliente.NuevaConsola(e.nuevoCliente(), strings.NewReader(strings.Join(guion, "\n")+"\n"), &salida)
	if err := c.Ejecutar(); err != nil {
		e.t.Fatal(err)
	}
	return salida.String()
}

func revisarPantalla(t *testing.T, salida string, prohibidas ...string) {
	t.Helper()
	// En una terminal real, la respuesta del usuario termina con Enter; aquí
	// la entrada no se ve, por eso se corta la línea después de cada pregunta.
	pantalla := strings.ReplaceAll(salida, ":  ", ":\n")
	for i, l := range strings.Split(pantalla, "\n") {
		if n := utf8.RuneCountInString(l); n > 80 {
			t.Errorf("línea %d con %d caracteres: %q", i+1, n, l)
		}
		if strings.Contains(l, "\x1b[") {
			t.Errorf("línea %d usa códigos de color", i+1)
		}
	}
	for _, p := range prohibidas {
		if strings.Contains(salida, p) {
			t.Errorf("la pantalla muestra %q", p)
		}
	}
	if os.Getenv("MOSTRAR_CONSOLA") != "" {
		t.Log("\n" + salida)
	}
}

// TestCP32ConsolaSupervisor recorre las 9 opciones del supervisor, con
// entradas inválidas, sin que el cliente se cierre (parte automatizable de
// CP-32; NVDA y los 5 usuarios se hacen a mano).
func TestCP32ConsolaSupervisor(t *testing.T) {
	e := base(t)
	salida := e.consola(
		"ana.perez", "clave-de-prueba-123",
		"x",           // opción inexistente
		"6", "Ventas", // crear canal
		"7", "1", "jorge.mora", "s", // agregar miembro
		"7", "1", "noexiste", "s", // usuario inexistente
		"1", "abc", "1", "Hola equipo, reunión a las 10", // número inválido y luego válido
		"1", "1", "", // mensaje vacío
		"2", "jorge.mora", "Te llamo",
		"3", "1", "0",
		"4", "0",
		"5", "0",
		"8", "1", "jorge.mora", "s", // quitar miembro
		"?", "0",
		"9", "s",
		"0",
	)
	for _, esperado := range []string{
		"[OK] Sesión iniciada", "[ERROR]", "[OK] Canal «Ventas» creado",
		"[OK] Mensaje enviado a Ventas", "Hola equipo, reunión a las 10",
		"[OK] Sesión cerrada", "El usuario no existe",
	} {
		if !strings.Contains(salida, esperado) {
			t.Errorf("falta %q en la pantalla", esperado)
		}
	}
	revisarPantalla(t, salida, "clave-de-prueba-123")
}

func TestCP32ConsolaTI(t *testing.T) {
	e := base(t)
	salida := e.consola(
		"carla.ruiz", "clave-de-prueba-123",
		"1", "luis.novillo", "Luis Novillo", "empleado", "Ventas", "2", "clave-temporal-2026",
		"3", "jorge.mora", "jefe",
		"3", "jorge.mora", "supervisor",
		"4", "2026-11-02", "2026-13-40",
		"4", "2026-11-02", "2026-11-06", "0",
		"2", "diego.leon", "s",
		"9", "s",
		"0",
	)
	for _, esperado := range []string{"[OK] Cuenta", "El rol no es válido", "Fecha no válida", "[OK] Sesión cerrada"} {
		if !strings.Contains(salida, esperado) {
			t.Errorf("falta %q en la pantalla", esperado)
		}
	}
	revisarPantalla(t, salida, "clave-de-prueba-123", "clave-temporal-2026")
}

func TestCP23ConsolaSinFastAPI(t *testing.T) {
	e := base(t)
	e.auth.caido = true
	salida := e.consola("ana.perez", "clave-de-prueba-123", "0")
	if !strings.Contains(salida, "[ERROR] Autenticación no disponible") || !strings.Contains(salida, "Hasta pronto") {
		t.Fatalf("pantalla:\n%s", salida)
	}
}
