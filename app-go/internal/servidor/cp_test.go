package servidor

// Pruebas del plan de la Fase 3 (Tabla 6). Cada función lleva el código del
// caso de prueba. Usan el servidor real sobre TLS (httptest), el cliente real
// y un FastAPI falso; la base de datos es el repositorio en memoria.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"chatempresarial/internal/cliente"
	"chatempresarial/internal/protocolo"
)

func (e *entorno) totalMensajes() int {
	r, err := e.repo.ResumenUso(context.Background(), time.Time{}, time.Now().AddDate(1, 0, 0))
	if err != nil {
		e.t.Fatal(err)
	}
	n := 0
	for _, v := range r.MensajesPorSede {
		n += v
	}
	return n
}

// marcadorCrudo abre WSS sin pasar por ClienteChat (para CP-04 a CP-06).
func (e *entorno) marcarCrudo(token string) (*websocket.Conn, *http.Response, error) {
	d := websocket.Dialer{TLSClientConfig: e.chat.Client().Transport.(*http.Transport).TLSClientConfig.Clone()}
	cab := http.Header{}
	if token != "" {
		cab.Set("Authorization", "Bearer "+token)
	}
	return d.Dial(strings.Replace(e.chat.URL, "https://", "wss://", 1)+"/chat", cab)
}

func TestCP02InicioSesionValido(t *testing.T) {
	e := base(t)
	c := e.entrar("ana.perez")
	if c.Token() == "" || c.Perfil().Usuario != "ana.perez" {
		t.Fatalf("perfil inesperado: %+v", c.Perfil())
	}
	if n := e.srv.contarUsuarios(); n != 1 {
		t.Fatalf("conexiones = %d, se esperaba 1", n)
	}
}

func TestCP03ClaveIncorrecta(t *testing.T) {
	e := base(t)
	c := e.nuevoCliente()
	err := c.IniciarSesion("ana.perez", "clave-errada-000")
	if !errors.Is(err, cliente.ErrCredenciales) {
		t.Fatalf("error = %v", err)
	}
	if c.Token() != "" || e.srv.contarUsuarios() != 0 {
		t.Fatal("no debe haber token ni conexión")
	}
	if err := c.Conectar(); !errors.Is(err, cliente.ErrSinSesion) {
		t.Fatalf("conectar sin sesión: %v", err)
	}
}

func TestCP04SinToken(t *testing.T) {
	e := base(t)
	antes := e.totalMensajes()
	_, resp, err := e.marcarCrudo("")
	if err == nil || resp == nil || resp.StatusCode != 401 {
		t.Fatalf("se esperaba 401, err=%v", err)
	}
	// Con una conexión válida, una petición sin token también se rechaza.
	c := e.entrar("ana.perez")
	sup := c
	id := e.canal(sup, "Ventas", "jorge.mora")
	conn, _, err := e.marcarCrudo(c.Token())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var bienvenida protocolo.Respuesta
	conn.ReadJSON(&bienvenida)
	conn.WriteJSON(protocolo.Peticion{ID: 1, Accion: protocolo.AccionEnviarMensaje, Datos: mustJSON(protocolo.DatosEnviar{SalaID: id, Texto: "sin sesión"})})
	var r protocolo.Respuesta
	conn.ReadJSON(&r)
	if r.Codigo != 401 {
		t.Fatalf("código = %d", r.Codigo)
	}
	if e.totalMensajes() != antes {
		t.Fatal("se guardó un mensaje sin sesión")
	}
}

func TestCP05TokenVencido(t *testing.T) {
	e := base(t)
	e.auth.mu.Lock()
	tok := e.auth.emitir(2, time.Now().Add(-time.Minute))
	e.auth.mu.Unlock()
	_, resp, err := e.marcarCrudo(tok)
	if err == nil || resp.StatusCode != 401 {
		t.Fatalf("se esperaba 401, err=%v", err)
	}
	// Sesión que vence con la conexión abierta: la revisión la cierra.
	c := e.entrar("jorge.mora")
	e.srv.ahora = func() time.Time { return time.Now().Add(16 * time.Minute) }
	defer func() { e.srv.ahora = time.Now }()
	if _, err := c.ListarSalas(); codigo(err) != 401 {
		t.Fatalf("se esperaba 401, error=%v", err)
	}
	select {
	case a := <-c.Avisos():
		t.Logf("aviso: %s %s", a.Tipo, a.Mensaje)
	case <-time.After(3 * time.Second):
	}
	if e.srv.contarUsuarios() != 0 {
		t.Fatal("la conexión debía cerrarse")
	}
}

func TestCP06TokenAlterado(t *testing.T) {
	e := base(t)
	c := e.entrar("ana.perez")
	tok := c.Token()
	alterado := tok[:len(tok)-1] + "x"
	if _, resp, err := e.marcarCrudo(alterado); err == nil || resp.StatusCode != 401 {
		t.Fatalf("se esperaba 401, err=%v", err)
	}
	c.FijarToken(alterado)
	if _, err := c.ListarSalas(); codigo(err) != 401 {
		t.Fatalf("se esperaba 401, error=%v", err)
	}
}

func TestCP07MensajeACanal(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	id := e.canal(ana, "Ventas", "jorge.mora", "diego.leon")
	jorge := e.entrar("jorge.mora")
	antes := e.totalMensajes()
	if _, err := ana.EnviarMensaje(id, "Hola equipo"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*cliente.ClienteChat{ana, jorge} {
		if txt, ok := esperarMensaje(t, c, 2*time.Second); !ok || txt != "Hola equipo" {
			t.Fatalf("no llegó el mensaje (%q)", txt)
		}
	}
	if d := e.totalMensajes() - antes; d != 1 {
		t.Fatalf("filas nuevas = %d", d)
	}
}

func TestCP08MensajesInvalidos(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	e.canal(ana, "Ventas", "jorge.mora")
	sofia := e.entrar("sofia.vera")
	soporte := e.canal(sofia, "Soporte")
	jorge := e.entrar("jorge.mora")
	antes := e.totalMensajes()
	casos := []struct {
		sala  int
		texto string
		cod   int
	}{
		{1, "", 400},
		{1, strings.Repeat("a", 2001), 400},
		{999, "hola", 404},
		{soporte, "hola", 403},
	}
	for _, k := range casos {
		_, err := jorge.EnviarMensaje(k.sala, k.texto)
		if codigo(err) != k.cod {
			t.Errorf("sala %d: código %d, se esperaba %d (%v)", k.sala, codigo(err), k.cod, err)
		}
	}
	if e.totalMensajes() != antes {
		t.Fatal("se guardó un mensaje inválido")
	}
}

func TestCP09MensajeDirecto(t *testing.T) {
	e := base(t)
	ana, jorge, diego := e.entrar("ana.perez"), e.entrar("jorge.mora"), e.entrar("diego.leon")
	if _, err := ana.EnviarDirecto("jorge.mora", "Te llamo"); err != nil {
		t.Fatal(err)
	}
	if txt, ok := esperarMensaje(t, jorge, 2*time.Second); !ok || txt != "Te llamo" {
		t.Fatal("el destinatario no recibió el directo")
	}
	if _, ok := esperarMensaje(t, diego, 500*time.Millisecond); ok {
		t.Fatal("un tercero recibió el directo")
	}
}

func TestCP10DirectoAInexistente(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	antes := e.totalMensajes()
	if _, err := ana.EnviarDirecto("noexiste", "hola"); codigo(err) != 404 {
		t.Fatalf("código %d (%v)", codigo(err), err)
	}
	if e.totalMensajes() != antes {
		t.Fatal("se guardó el mensaje")
	}
}

func TestCP11RecepcionEnTiempoReal(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	id := e.canal(ana, "Ventas", "jorge.mora")
	jorge, pedro := e.entrar("jorge.mora"), e.entrar("pedro.gomez")
	inicio := time.Now()
	ana.EnviarMensaje(id, "Aviso")
	if txt, ok := esperarMensaje(t, jorge, 500*time.Millisecond); !ok || txt != "Aviso" {
		t.Fatal("B no recibió el mensaje en 500 ms")
	}
	t.Logf("B lo recibió en %v", time.Since(inicio))
	if _, ok := esperarMensaje(t, pedro, 300*time.Millisecond); ok {
		t.Fatal("C (no miembro) recibió el mensaje")
	}
}

func TestCP12Historial(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	id := e.canal(ana, "Ventas", "jorge.mora")
	base := time.Now().Add(-3 * time.Hour)
	for i := 0; i < 150; i++ {
		m := &protocolo.Mensaje{SalaID: id, AutorID: 2, Texto: "carga", SedeOrigen: "Guayaquil", EnviadoEn: base.Add(time.Duration(i) * time.Second)}
		e.repo.GuardarMensaje(context.Background(), m)
	}
	jorge, pedro := e.entrar("jorge.mora"), e.entrar("pedro.gomez")
	lista, err := jorge.PedirHistorial(id, 100)
	if err != nil || len(lista) != 100 {
		t.Fatalf("historial: %d elementos, %v", len(lista), err)
	}
	if !sort.SliceIsSorted(lista, func(i, j int) bool { return lista[i].EnviadoEn.Before(lista[j].EnviadoEn) }) {
		t.Fatal("fechas no ascendentes")
	}
	if l, err := pedro.PedirHistorial(id, 100); codigo(err) != 403 || len(l) != 0 {
		t.Fatalf("no miembro: código %d, %d mensajes", codigo(err), len(l))
	}
}

func TestCP13ListarSalas(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	e.canal(ana, "Ventas", "jorge.mora")
	e.canal(ana, "Ventas-GYE", "jorge.mora")
	ana.EnviarDirecto("jorge.mora", "hola")
	jorge := e.entrar("jorge.mora")
	l, err := jorge.ListarSalas()
	if err != nil || len(l) != 3 {
		t.Fatalf("salas = %d, %v", len(l), err)
	}
	e.usuario("nuevo.usuario", "empleado", "Ventas", 1)
	n := e.entrar("nuevo.usuario")
	if l, err := n.ListarSalas(); err != nil || len(l) != 0 {
		t.Fatalf("usuario nuevo: %d salas, %v", len(l), err)
	}
}

func TestCP14Conectados(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	contar := func() int {
		l, err := ana.VerConectados()
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	n := contar()
	pedro := e.entrar("pedro.gomez")
	n1 := contar()
	pedro.Desconectar()
	time.Sleep(200 * time.Millisecond)
	n2 := contar()
	if n1 != n+1 || n2 != n {
		t.Fatalf("conteos %d, %d, %d", n, n1, n2)
	}
}

func TestCP15CrearCanal(t *testing.T) {
	e := base(t)
	sofia, pedro := e.entrar("sofia.vera"), e.entrar("pedro.gomez")
	if _, err := sofia.CrearCanal("Soporte-GYE"); err != nil {
		t.Fatal(err)
	}
	if _, err := pedro.CrearCanal("Otro"); codigo(err) != 403 {
		t.Fatalf("empleado: %d", codigo(err))
	}
	if _, err := sofia.CrearCanal("Soporte-GYE"); codigo(err) != 409 {
		t.Fatalf("nombre repetido: %d", codigo(err))
	}
	if l, _ := sofia.ListarSalas(); len(l) != 1 {
		t.Fatalf("salas = %d", len(l))
	}
}

func TestCP16AgregarMiembro(t *testing.T) {
	e := base(t)
	sofia := e.entrar("sofia.vera")
	s, _ := sofia.CrearCanal("Soporte-GYE")
	casos := []struct {
		usuario string
		cod     int
	}{
		{"pedro.gomez", 200}, {"pedro.gomez", 400}, {"noexiste", 404}, {"jorge.mora", 403},
	}
	for _, k := range casos {
		if err := sofia.AgregarMiembro(s.ID, k.usuario); codigo(err) != k.cod {
			t.Errorf("%s: código %d, se esperaba %d", k.usuario, codigo(err), k.cod)
		}
	}
	sala, _ := e.repo.BuscarSala(context.Background(), s.ID)
	if len(sala.Miembros()) != 2 { // supervisora + pedro
		t.Fatalf("miembros = %d", len(sala.Miembros()))
	}
}

func TestCP17QuitarMiembro(t *testing.T) {
	e := base(t)
	sofia := e.entrar("sofia.vera")
	id := e.canal(sofia, "Soporte-GYE", "pedro.gomez")
	pedro := e.entrar("pedro.gomez")
	if err := sofia.QuitarMiembro(id, "pedro.gomez"); err != nil {
		t.Fatal(err)
	}
	sofia.EnviarMensaje(id, "Ya no te llega")
	if _, ok := esperarMensaje(t, pedro, 500*time.Millisecond); ok {
		t.Fatal("el quitado recibió el mensaje")
	}
	if _, err := pedro.PedirHistorial(id, 50); codigo(err) != 403 {
		t.Fatalf("historial: %d", codigo(err))
	}
}

func TestCP18CrearCuenta(t *testing.T) {
	e := base(t)
	ti := e.entrar("carla.ruiz")
	if _, err := ti.CrearCuenta("luis.novillo", "Luis Novillo", "clave-temporal-2026", "empleado", "Ventas", 2); err != nil {
		t.Fatal(err)
	}
	c := e.nuevoCliente()
	if err := c.IniciarSesion("luis.novillo", "clave-temporal-2026"); err != nil {
		t.Fatalf("login de la cuenta nueva: %v", err)
	}
	if _, err := ti.CrearCuenta("luis.novillo", "Luis Novillo", "clave-temporal-2026", "empleado", "Ventas", 2); err == nil {
		t.Fatal("el usuario repetido debía rechazarse")
	}
	if _, err := ti.CrearCuenta("x", "Sin datos", "corta", "jefe", "", 9); codigo(err) == 200 {
		t.Fatal("datos inválidos aceptados")
	}
}

func TestCP19DesactivarCuenta(t *testing.T) {
	e := base(t)
	ti := e.entrar("carla.ruiz")
	sofia := e.entrar("sofia.vera")
	id := e.canal(sofia, "Soporte-GYE", "pedro.gomez")
	pedro := e.entrar("pedro.gomez")
	pedro.EnviarMensaje(id, "Mensaje que debe conservarse")
	if err := ti.DesactivarCuenta("pedro.gomez"); err != nil {
		t.Fatal(err)
	}
	select {
	case a := <-pedro.Avisos():
		if a.Tipo != protocolo.AvisoSesionCerrada {
			t.Fatalf("aviso %+v", a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("la conexión no se cerró")
	}
	if err := e.nuevoCliente().IniciarSesion("pedro.gomez", "clave-de-prueba-123"); !errors.Is(err, cliente.ErrCredenciales) {
		t.Fatalf("login de cuenta desactivada: %v", err)
	}
	if l, _ := sofia.PedirHistorial(id, 50); len(l) != 1 {
		t.Fatal("el historial no se conservó")
	}
}

func TestCP20AsignarRol(t *testing.T) {
	e := base(t)
	ti := e.entrar("carla.ruiz")
	if err := ti.AsignarRol("jorge.mora", "supervisor"); err != nil {
		t.Fatal(err)
	}
	jorge := e.entrar("jorge.mora")
	if _, err := jorge.CrearCanal("Ventas-Quito"); err != nil {
		t.Fatalf("con el rol nuevo: %v", err)
	}
	if err := ti.AsignarRol("jorge.mora", "jefe"); codigo(err) != 422 {
		t.Fatalf("rol inválido: %d (%v)", codigo(err), err)
	}
	u, _ := e.repo.BuscarUsuario(context.Background(), "jorge.mora")
	if u.Rol() != "supervisor" {
		t.Fatalf("rol = %s", u.Rol())
	}
}

func TestCP21Estadisticas(t *testing.T) {
	e := base(t)
	zona, _ := time.LoadLocation("America/Guayaquil")
	carga := map[string]int{"Quito": 7, "Guayaquil": 5}
	dia := time.Date(2026, 11, 3, 10, 0, 0, 0, zona)
	for sede, n := range carga {
		for i := 0; i < n; i++ {
			e.repo.GuardarMensaje(context.Background(), &protocolo.Mensaje{SalaID: 1, AutorID: 2, Texto: "x", SedeOrigen: sede, EnviadoEn: dia})
		}
	}
	// Fuera del periodo: no debe contarse.
	e.repo.GuardarMensaje(context.Background(), &protocolo.Mensaje{SalaID: 1, AutorID: 2, Texto: "x", SedeOrigen: "Quito", EnviadoEn: dia.AddDate(0, 0, 10)})
	ti := e.entrar("carla.ruiz")
	r, err := ti.VerEstadisticas("2026-11-02", "2026-11-06")
	if err != nil {
		t.Fatal(err)
	}
	for sede, n := range carga {
		if r.MensajesPorSede[sede] != n {
			t.Errorf("%s: %d, se esperaba %d", sede, r.MensajesPorSede[sede], n)
		}
	}
	if r.MensajesPorHora[10] != 12 {
		t.Errorf("hora 10: %d", r.MensajesPorHora[10])
	}
	jorge := e.entrar("jorge.mora")
	if _, err := jorge.VerEstadisticas("2026-11-02", "2026-11-06"); codigo(err) != 403 {
		t.Fatalf("empleado: %d", codigo(err))
	}
}

func TestCP22CerrarSesion(t *testing.T) {
	e := base(t)
	ana, jorge := e.entrar("ana.perez"), e.entrar("jorge.mora")
	antes, _ := ana.VerConectados()
	tok := jorge.Token()
	if _, err := jorge.Desconectar(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	despues, _ := ana.VerConectados()
	if len(despues) != len(antes)-1 {
		t.Fatalf("conectados %d → %d", len(antes), len(despues))
	}
	if e.repo.ContarMetricas("duracion_sesion_min") != 1 {
		t.Fatal("no se registró la duración")
	}
	jorge.FijarToken(tok)
	if _, err := jorge.ListarSalas(); err == nil {
		t.Fatal("la conexión cerrada aceptó una petición")
	}
	if _, resp, err := e.marcarCrudo(tok); err == nil || resp.StatusCode != 401 {
		t.Fatal("el token cerrado debía rechazarse")
	}
}

func TestCP23FastAPICaida(t *testing.T) {
	e := base(t)
	ti := e.entrar("carla.ruiz")
	jorge := e.entrar("jorge.mora")
	e.auth.mu.Lock()
	e.auth.caido = true
	e.auth.mu.Unlock()
	inicio := time.Now()
	err := e.nuevoCliente().IniciarSesion("ana.perez", "clave-de-prueba-123")
	if !errors.Is(err, cliente.ErrAuthNoDisponible) || time.Since(inicio) > 10*time.Second {
		t.Fatalf("login: %v en %v", err, time.Since(inicio))
	}
	if _, err := ti.CrearCuenta("cuenta.nueva", "Cuenta Nueva", "clave-temporal-2026", "empleado", "Ventas", 1); err == nil {
		t.Fatal("la cuenta no debía crearse")
	}
	if _, err := e.repo.BuscarUsuario(context.Background(), "cuenta.nueva"); err == nil {
		t.Fatal("se guardó el perfil")
	}
	// Sin FastAPI no se entregan datos protegidos, y el cliente sigue abierto.
	if _, err := jorge.ListarSalas(); codigo(err) != 503 {
		t.Fatalf("operación protegida: %d (%v)", codigo(err), err)
	}
	e.auth.mu.Lock()
	e.auth.caido = false
	e.auth.mu.Unlock()
	if _, err := jorge.ListarSalas(); err != nil {
		t.Fatalf("tras volver FastAPI: %v", err)
	}
}

func TestCP24BaseDeDatosCaida(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	id := e.canal(ana, "Ventas")
	e.repo.Caida = true
	defer func() { e.repo.Caida = false }()
	if _, err := ana.PedirHistorial(id, 50); codigo(err) != 503 {
		t.Fatalf("historial: %d (%v)", codigo(err), err)
	}
	if _, err := ana.VerConectados(); err != nil {
		t.Fatalf("conectados: %v", err)
	}
}

func TestCP25Reconexion(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	e.srv.cerrarTodas("El servidor se está reiniciando.")
	inicio := time.Now()
	select {
	case a := <-ana.Avisos():
		if a.Tipo != "desconectado" {
			t.Fatalf("aviso %+v", a)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("sin aviso en 10 s")
	}
	intentos := 0
	if err := ana.Reconectar(func(i, _ int) { intentos = i }); err != nil {
		t.Fatal(err)
	}
	if time.Since(inicio) > 30*time.Second || intentos > 5 {
		t.Fatalf("reconexión en %v, %d intentos", time.Since(inicio), intentos)
	}
	if _, err := ana.ListarSalas(); err != nil {
		t.Fatal(err)
	}
}

func TestCP26Recorrido(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	id := e.canal(ana, "Ventas", "jorge.mora")
	jorge := e.entrar("jorge.mora")
	pasos := 0
	if _, err := ana.EnviarMensaje(id, "Recorrido CP-26"); err == nil {
		pasos++ // 1. Ana envía
	}
	if txt, ok := esperarMensaje(t, jorge, 2*time.Second); ok && txt == "Recorrido CP-26" {
		pasos++ // 2. Jorge lo recibe
	}
	if _, err := jorge.Desconectar(); err == nil {
		pasos++ // 3. Jorge cierra sesión
	}
	jorge2 := e.entrar("jorge.mora")
	pasos++ // 4. vuelve a iniciar sesión
	l, err := jorge2.PedirHistorial(id, 20)
	if err == nil {
		pasos++ // 5. consulta el historial
	}
	if len(l) > 0 && l[len(l)-1].Texto == "Recorrido CP-26" && l[len(l)-1].SedeOrigen == "Guayaquil" {
		pasos++ // 6. el mensaje está con su sede
	}
	if pasos != 6 {
		t.Fatalf("%d de 6 pasos", pasos)
	}
}

func TestCP30MinimoPrivilegioYEntradas(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	id := e.canal(ana, "Ventas", "jorge.mora")
	jorge := e.entrar("jorge.mora")
	// 1. Las 4 operaciones del administrador de TI (en el servidor de chat).
	prohibidas := []error{
		func() error {
			_, err := jorge.RegistrarPerfil(protocolo.Perfil{Usuario: "otro.usuario", Nombre: "Otro", Rol: "empleado", Area: "Ventas", SedeID: 1})
			return err
		}(),
		jorge.DesactivarCuenta("diego.leon"),
		jorge.AsignarRol("diego.leon", "supervisor"),
		func() error { _, err := jorge.VerEstadisticas("2026-11-01", "2026-11-30"); return err }(),
	}
	for i, err := range prohibidas {
		if c := codigo(err); c != 403 {
			t.Errorf("operación %d: código %d (%v)", i+1, c, err)
		}
	}
	// 2. Veinte entradas inválidas.
	antes := e.totalMensajes()
	largo := strings.Repeat("ñ", 2001)
	invalidas := []func() error{
		func() error { _, err := jorge.EnviarMensaje(id, ""); return err },
		func() error { _, err := jorge.EnviarMensaje(id, "   "); return err },
		func() error { _, err := jorge.EnviarMensaje(id, largo); return err },
		func() error { _, err := jorge.EnviarMensaje(0, "hola"); return err },
		func() error { _, err := jorge.EnviarMensaje(-1, "hola"); return err },
		func() error { _, err := jorge.EnviarMensaje(999, "hola"); return err },
		func() error { _, err := jorge.EnviarDirecto("", "hola"); return err },
		func() error { _, err := jorge.EnviarDirecto("noexiste", "hola"); return err },
		func() error { _, err := jorge.EnviarDirecto("diego.leon", ""); return err },
		func() error { _, err := jorge.EnviarDirecto("Usuario Con Espacios", "hola"); return err },
		func() error { _, err := jorge.PedirHistorial(999, 10); return err },
		func() error { _, err := jorge.PedirHistorial(0, 10); return err },
		func() error { _, err := ana.CrearCanal(""); return err },
		func() error { _, err := ana.CrearCanal(strings.Repeat("c", 80)); return err },
		func() error { return ana.AgregarMiembro(999, "diego.leon") },
		func() error { return ana.AgregarMiembro(id, "noexiste") },
		func() error { return ana.AgregarMiembro(id, "") },
		func() error { return ana.QuitarMiembro(id, "diego.leon") },
		func() error { return ana.QuitarMiembro(999, "jorge.mora") },
		func() error { _, err := jorge.EnviarDirecto("jorge.mora", "a mí mismo"); return err },
	}
	for i, f := range invalidas {
		if c := codigo(f()); c != 400 && c != 404 {
			t.Errorf("entrada %d: código %d", i+1, c)
		}
	}
	if e.totalMensajes() != antes {
		t.Fatal("una entrada inválida cambió la base")
	}
	// 3. Con el reloj adelantado 8 h, 20 peticiones con el mismo token: 401.
	e.srv.ahora = func() time.Time { return time.Now().Add(8 * time.Hour) }
	defer func() { e.srv.ahora = time.Now }()
	n401 := 0
	for i := 0; i < 20; i++ {
		c := e.nuevoCliente()
		c.FijarToken(ana.Token())
		if err := c.Conectar(); err != nil {
			continue
		}
		if _, err := c.ListarSalas(); codigo(err) == 401 {
			n401++
		}
	}
	if n401 != 20 {
		t.Fatalf("%d de 20 respuestas 401", n401)
	}
}

func TestCP30SesionRevocadaSeCierraAntesDe60s(t *testing.T) {
	e := base(t)
	jorge := e.entrar("jorge.mora")
	e.auth.mu.Lock()
	for _, tk := range e.auth.tokens {
		tk.revocado = true
	}
	e.auth.mu.Unlock()
	e.srv.RevisarAhora(context.Background()) // la ronda que corre cada 30 s
	select {
	case a := <-jorge.Avisos():
		if a.Tipo != protocolo.AvisoSesionCerrada {
			t.Fatalf("aviso %+v", a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("la conexión revocada no se cerró")
	}
}

// Si FastAPI no responde en la ronda de 30 s, la conexión se cierra: no se
// mantiene una sesión que no se pudo validar (guía de continuidad).
func TestCP23RondaSinFastAPICierraConexion(t *testing.T) {
	e := base(t)
	jorge := e.entrar("jorge.mora")
	e.auth.mu.Lock()
	e.auth.caido = true
	e.auth.mu.Unlock()
	e.srv.RevisarAhora(context.Background())
	select {
	case a := <-jorge.Avisos():
		if a.Tipo != protocolo.AvisoSesionCerrada {
			t.Fatalf("aviso %+v", a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("la conexión sin validar siguió abierta")
	}
}

func TestCP33LimitesPorCuenta(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	id := e.canal(ana, "Ventas")
	for i := 1; i < MaxConexionesPorCuenta; i++ {
		c := e.nuevoCliente()
		c.FijarToken(ana.Token())
		if err := c.Conectar(); err != nil {
			t.Fatalf("conexión %d: %v", i+1, err)
		}
	}
	extra := e.nuevoCliente()
	extra.FijarToken(ana.Token())
	if err := extra.Conectar(); codigo(err) != 429 {
		t.Fatalf("sexta conexión: %v", err)
	}
	var n429 int
	for i := 0; i < MaxMensajesPorMinuto+1; i++ {
		if _, err := ana.EnviarMensaje(id, "carga"); codigo(err) == 429 {
			n429++
		}
	}
	if n429 != 1 {
		t.Fatalf("respuestas 429 = %d", n429)
	}
}

func TestCP34Metricas(t *testing.T) {
	e := base(t)
	ana := e.entrar("ana.perez")
	id := e.canal(ana, "Ventas", "jorge.mora")
	clientes := []*cliente.ClienteChat{ana}
	for i := 0; i < 4; i++ {
		clientes = append(clientes, e.entrar("jorge.mora"))
	}
	enviados := 0
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, c := range clientes {
		wg.Add(1)
		go func(c *cliente.ClienteChat) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if _, err := c.EnviarMensaje(id, "métrica"); err == nil {
					mu.Lock()
					enviados++
					mu.Unlock()
				}
			}
		}(c)
	}
	wg.Wait()
	if got := e.repo.ContarMetricas("latencia_ms"); got != enviados {
		t.Fatalf("métricas de latencia %d, mensajes %d", got, enviados)
	}
	if got := e.repo.ContarMetricas("conectados"); got != len(clientes) {
		t.Fatalf("métricas de conexión %d, conexiones %d", got, len(clientes))
	}
}

func TestCP29CertificadoNoConfiable(t *testing.T) {
	// CP-29 (parte automatizable): el cliente rechaza un servidor cuyo
	// certificado no viene de la CA configurada, así la clave nunca sale
	// hacia un servidor falso.
	e := base(t)
	clave, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	plantilla := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "CA ajena"},
		NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign}
	der, _ := x509.CreateCertificate(rand.Reader, plantilla, plantilla, &clave.PublicKey, clave)
	caAjena := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	otro, err := cliente.NuevoClienteChat(strings.Replace(e.chat.URL, "https://", "wss://", 1)+"/chat", e.api.URL, caAjena)
	if err != nil {
		t.Fatal(err)
	}
	if err := otro.IniciarSesion("ana.perez", "clave-de-prueba-123"); !errors.Is(err, cliente.ErrAuthNoDisponible) {
		t.Fatalf("aceptó un certificado no confiable: %v", err)
	}
	if len(e.auth.tokens) != 0 {
		t.Fatal("FastAPI emitió un token")
	}
}
