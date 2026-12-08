package cliente

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"

	"chatempresarial/internal/protocolo"
)

const anchoLinea = 78

// Consola muestra los menús y los mensajes, lee las opciones del teclado y
// presenta los errores. Solo usa texto plano (sin colores ni dibujos) para que
// la lea un lector de pantalla (RNF-05).
type Consola struct {
	cliente *ClienteChat
	entrada *bufio.Reader
	salida  io.Writer
	archivo *os.File // entrada estándar, para leer la clave sin eco

	mu           sync.Mutex
	sesionFin    bool
	borrador     *borrador
	temporizador *time.Timer
}

type borrador struct {
	salaID  int
	destino string
	texto   string
}

// NuevaConsola crea la consola sobre la entrada y la salida indicadas.
func NuevaConsola(cliente *ClienteChat, entrada io.Reader, salida io.Writer) *Consola {
	c := &Consola{cliente: cliente, entrada: bufio.NewReader(entrada), salida: salida}
	if f, ok := entrada.(*os.File); ok {
		c.archivo = f
	}
	return c
}

func (c *Consola) linea(formato string, args ...any) {
	fmt.Fprintf(c.salida, formato+"\n", args...)
}

// ajustar divide un texto largo en líneas de hasta 78 caracteres (criterio A4).
func ajustar(texto string, sangria string) []string {
	var lineas []string
	for _, parrafo := range strings.Split(texto, "\n") {
		actual := sangria
		for _, palabra := range strings.Fields(parrafo) {
			for len([]rune(palabra)) > anchoLinea-len(sangria) {
				r := []rune(palabra)
				corte := anchoLinea - len(sangria)
				if actual != sangria {
					lineas = append(lineas, actual)
					actual = sangria
				}
				lineas = append(lineas, sangria+string(r[:corte]))
				palabra = string(r[corte:])
			}
			if len([]rune(actual))+len([]rune(palabra))+1 > anchoLinea && actual != sangria {
				lineas = append(lineas, actual)
				actual = sangria
			}
			if actual == sangria {
				actual += palabra
			} else {
				actual += " " + palabra
			}
		}
		lineas = append(lineas, actual)
	}
	return lineas
}

func (c *Consola) texto(t string) {
	for _, l := range ajustar(t, " ") {
		c.linea("%s", l)
	}
}

func (c *Consola) ok(formato string, args ...any) {
	c.texto("[OK] " + fmt.Sprintf(formato, args...))
}

// mostrarError presenta el error con [ERROR], qué pasó y qué hacer (A5).
func (c *Consola) mostrarError(err error) {
	t := err.Error()
	if t != "" {
		r := []rune(t)
		t = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	if !strings.HasSuffix(t, ".") {
		t += "."
	}
	c.texto("[ERROR] " + t)
}

// leerLinea lee una línea; devuelve io.EOF si se cerró la entrada.
func (c *Consola) leerLinea() (string, error) {
	t, err := c.entrada.ReadString('\n')
	if err != nil && (t == "" || !errors.Is(err, io.EOF)) {
		return "", io.EOF
	}
	return strings.TrimRight(t, "\r\n"), nil
}

// pedirDato muestra la etiqueta y lee la respuesta. "0" significa volver.
func (c *Consola) pedirDato(etiqueta string) (string, bool, error) {
	fmt.Fprintf(c.salida, " %s: ", etiqueta)
	t, err := c.leerLinea()
	if err != nil {
		return "", false, err
	}
	t = strings.TrimSpace(t)
	return t, t == "0", nil
}

// pedirClave lee la clave sin mostrarla, ni siquiera con asteriscos (A10).
func (c *Consola) pedirClave(etiqueta string) (string, error) {
	fmt.Fprintf(c.salida, " %s (no se mostrará al escribir): ", etiqueta)
	if c.archivo != nil && term.IsTerminal(int(c.archivo.Fd())) {
		b, err := term.ReadPassword(int(c.archivo.Fd()))
		fmt.Fprintln(c.salida)
		return string(b), err
	}
	return c.leerLinea()
}

func (c *Consola) pedirNumero(etiqueta string) (int, bool, error) {
	for {
		t, volver, err := c.pedirDato(etiqueta)
		if err != nil || volver {
			return 0, volver, err
		}
		n, errN := strconv.Atoi(t)
		if errN == nil && n > 0 {
			return n, false, nil
		}
		c.mostrarError(errors.New("escriba un número entero mayor que 0, o 0 para volver"))
	}
}

func (c *Consola) confirmar(pregunta string) (bool, error) {
	for {
		t, _, err := c.pedirDato(pregunta + " (s/n)")
		if err != nil {
			return false, err
		}
		switch strings.ToLower(t) {
		case "s", "si", "sí":
			return true, nil
		case "n", "no", "0":
			return false, nil
		}
		c.mostrarError(errors.New("responda s o n"))
	}
}

// Ejecutar muestra el inicio de sesión y el menú hasta que el usuario sale.
func (c *Consola) Ejecutar() error {
	go c.escucharServidor()
	for {
		salir, err := c.iniciarSesion()
		if err != nil || salir {
			if c.cliente.SesionVigente() {
				c.cliente.Desconectar()
			}
			c.linea(" Hasta pronto.")
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if err := c.menu(); err != nil {
			if c.cliente.SesionVigente() {
				c.cliente.Desconectar()
			}
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func nombreRol(rol string) string {
	switch rol {
	case "supervisor":
		return "Supervisor de área"
	case "ti":
		return "Administrador de TI (gestión de cuentas)"
	}
	return "Empleado"
}

func (c *Consola) iniciarSesion() (bool, error) {
	for {
		c.linea("")
		c.linea(" CHAT EMPRESARIAL - Grupo 10")
		c.linea(" Iniciar sesión (escriba 0 para salir)")
		usuario, volver, err := c.pedirDato("Usuario (por ejemplo ana.perez)")
		if err != nil || volver {
			return true, err
		}
		clave, err := c.pedirClave("Clave")
		if err != nil {
			return true, err
		}
		err = c.cliente.IniciarSesion(usuario, clave)
		clave = ""
		if err == nil {
			err = c.cliente.Conectar()
		}
		if err != nil {
			c.mostrarError(err)
			continue
		}
		p := c.cliente.Perfil()
		c.mu.Lock()
		c.sesionFin = false
		c.mu.Unlock()
		c.ok("Sesión iniciada. %s - %s - %s", p.Nombre, nombreRol(p.Rol), p.Sede)
		c.texto(fmt.Sprintf("Su sesión vence a las %s. Le avisaremos 2 minutos antes.", c.cliente.VenceEn().Format("15:04")))
		c.programarAviso()
		c.ofrecerBorrador()
		return false, nil
	}
}

// programarAviso avisa 2 minutos antes de que venza la sesión (criterio A8).
func (c *Consola) programarAviso() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.temporizador != nil {
		c.temporizador.Stop()
	}
	espera := time.Until(c.cliente.VenceEn()) - 2*time.Minute
	if espera < 0 {
		espera = 0
	}
	c.temporizador = time.AfterFunc(espera, func() {
		c.texto("[AVISO] Su sesión vence en 2 minutos. Si vence, inicie sesión de nuevo: el mensaje que esté escribiendo no se pierde.")
	})
}

func (c *Consola) ofrecerBorrador() {
	c.mu.Lock()
	b := c.borrador
	c.mu.Unlock()
	if b == nil {
		return
	}
	c.texto("Tiene un mensaje que no se envió: «" + recortar(b.texto, 50) + "»")
	si, err := c.confirmar("¿Enviarlo ahora?")
	if err != nil {
		return
	}
	c.mu.Lock()
	c.borrador = nil
	c.mu.Unlock()
	if !si {
		return
	}
	if b.destino != "" {
		c.enviarDirectoTexto(b.destino, b.texto)
	} else {
		c.enviarCanalTexto(b.salaID, b.texto)
	}
}

func recortar(t string, n int) string {
	r := []rune(t)
	if len(r) <= n {
		return t
	}
	return string(r[:n]) + "..."
}

// escucharServidor muestra los mensajes nuevos y los avisos del servidor.
func (c *Consola) escucharServidor() {
	for {
		select {
		case m := <-c.cliente.RecibirMensajes():
			if m.AutorID != c.cliente.Perfil().ID {
				c.mostrarMensaje(m, true)
			}
		case a := <-c.cliente.Avisos():
			if a.Tipo == protocolo.AvisoSesionCerrada {
				c.mu.Lock()
				c.sesionFin = true
				c.mu.Unlock()
				c.texto("[AVISO] " + a.Mensaje + " Pulse Enter para continuar.")
				continue
			}
			c.mu.Lock()
			fin := c.sesionFin
			c.mu.Unlock()
			if fin {
				continue
			}
			err := c.cliente.Reconectar(func(i, total int) {
				c.texto(fmt.Sprintf("[ERROR] Servidor no disponible. Reintentando (%d de %d)...", i, total))
			})
			if err != nil {
				c.mu.Lock()
				c.sesionFin = true
				c.mu.Unlock()
				c.mostrarError(fmt.Errorf("no se pudo reconectar: %v. Pulse Enter e inicie sesión de nuevo", err))
			} else {
				c.ok("Conexión recuperada.")
			}
		}
	}
}

// mostrarMensaje presenta un mensaje con su sala, autor, sede y hora.
func (c *Consola) mostrarMensaje(m protocolo.Mensaje, nuevo bool) {
	hora := m.EnviadoEn.Local().Format("15:04")
	donde := "Canal " + m.SalaNombre
	if m.SalaTipo == "directo" {
		donde = "Directo"
	}
	if nuevo {
		c.texto(fmt.Sprintf("[NUEVO] %s - %s (%s) %s:", donde, m.AutorNombre, m.SedeOrigen, hora))
		for _, l := range ajustar(m.Texto, "   ") {
			c.linea("%s", l)
		}
		return
	}
	c.texto(fmt.Sprintf("%s %s (%s): %s", hora, m.AutorNombre, m.SedeOrigen, m.Texto))
}

func (c *Consola) terminada() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sesionFin || !c.cliente.SesionVigente()
}

// mostrarMenu presenta las opciones según el rol que devolvió el servidor.
func (c *Consola) mostrarMenu(rol string) {
	p := c.cliente.Perfil()
	c.linea("")
	if rol == "ti" {
		c.texto(fmt.Sprintf("MENÚ DE ADMINISTRACIÓN - %s (%s, %s)", p.Nombre, nombreRol(rol), p.Sede))
		for _, o := range []string{"1. Crear cuenta", "2. Desactivar cuenta", "3. Asignar rol", "4. Consultar estadísticas", "5. Ver usuarios conectados"} {
			c.linea("  %s", o)
		}
	} else {
		c.texto(fmt.Sprintf("MENÚ PRINCIPAL - %s (%s, %s)", p.Nombre, nombreRol(rol), p.Sede))
		opciones := []string{"1. Enviar mensaje a canal", "2. Enviar mensaje directo", "3. Consultar historial",
			"4. Listar canales y chats", "5. Ver usuarios conectados"}
		if rol == "supervisor" {
			opciones = append(opciones, "6. Crear canal", "7. Agregar miembro a un canal", "8. Quitar miembro de un canal")
		}
		for _, o := range opciones {
			c.linea("  %s", o)
		}
	}
	c.linea("  9. Cerrar sesión")
	c.linea("  ?. Ayuda y privacidad")
	fmt.Fprint(c.salida, " Elija una opción y pulse Enter: ")
}

// leerOpcion lee la opción del menú.
func (c *Consola) leerOpcion() (string, error) {
	t, err := c.leerLinea()
	return strings.TrimSpace(t), err
}

func (c *Consola) menu() error {
	for {
		if c.terminada() {
			c.linea(" La sesión terminó. Inicie sesión de nuevo.")
			return nil
		}
		rol := c.cliente.Perfil().Rol
		c.mostrarMenu(rol)
		op, err := c.leerOpcion()
		if err != nil {
			return err
		}
		if c.terminada() {
			continue
		}
		if op == "9" {
			if si, err := c.confirmar("¿Cerrar sesión?"); err != nil {
				return err
			} else if si {
				d, err := c.cliente.Desconectar()
				if err != nil {
					c.mostrarError(err)
				}
				c.ok("Sesión cerrada. Duración: %d min.", int(d.Minutes()+0.5))
				return nil
			}
			continue
		}
		if op == "?" {
			c.mostrarAyuda()
			continue
		}
		var errOp error
		if rol == "ti" {
			errOp = c.opcionTI(op)
		} else {
			errOp = c.opcionChat(op, rol == "supervisor")
		}
		if errors.Is(errOp, io.EOF) {
			return errOp
		}
	}
}

func (c *Consola) opcionChat(op string, supervisor bool) error {
	switch op {
	case "1":
		return c.pantallaEnviarCanal()
	case "2":
		return c.pantallaEnviarDirecto()
	case "3":
		return c.pantallaHistorial()
	case "4":
		return c.pantallaSalas()
	case "5":
		return c.pantallaConectados()
	}
	if supervisor {
		switch op {
		case "6":
			return c.pantallaCrearCanal()
		case "7":
			return c.pantallaMiembro(true)
		case "8":
			return c.pantallaMiembro(false)
		}
	}
	c.mostrarError(errors.New("opción no válida. Escriba uno de los números del menú o ? para ayuda"))
	return nil
}

func (c *Consola) opcionTI(op string) error {
	switch op {
	case "1":
		return c.pantallaCrearCuenta()
	case "2":
		return c.pantallaDesactivar()
	case "3":
		return c.pantallaAsignarRol()
	case "4":
		return c.pantallaEstadisticas()
	case "5":
		return c.pantallaConectados()
	}
	c.mostrarError(errors.New("opción no válida. Escriba uno de los números del menú o ? para ayuda"))
	return nil
}

// fallo muestra el error; si la sesión venció, lo indica.
func (c *Consola) fallo(err error) {
	if errors.Is(err, ErrSesionVencida) {
		c.mu.Lock()
		c.sesionFin = true
		c.mu.Unlock()
	}
	c.mostrarError(err)
}

func (c *Consola) mostrarSalas(tipo string) ([]protocolo.SalaResumen, error) {
	salas, err := c.cliente.ListarSalas()
	if err != nil {
		return nil, err
	}
	var partes []string
	var lista []protocolo.SalaResumen
	for _, s := range salas {
		if tipo == "" || s.Tipo == tipo {
			partes = append(partes, fmt.Sprintf("%d. %s", s.ID, s.Nombre))
			lista = append(lista, s)
		}
	}
	if len(lista) == 0 {
		c.texto("No tiene canales todavía. Pida al supervisor de su área que lo agregue.")
		return nil, nil
	}
	c.texto("Sus canales: " + strings.Join(partes, ", "))
	return lista, nil
}

func (c *Consola) pantallaEnviarCanal() error {
	c.linea("")
	c.linea(" ENVIAR MENSAJE A CANAL (0 = volver)")
	if _, err := c.mostrarSalas("canal"); err != nil {
		c.fallo(err)
		return nil
	}
	sala, volver, err := c.pedirNumero("Número del canal")
	if err != nil || volver {
		return err
	}
	c.linea(" Mensaje (máximo %d caracteres):", protocolo.MaxCaracteres)
	texto, err := c.leerLinea()
	if err != nil {
		return err
	}
	if strings.TrimSpace(texto) == "0" {
		return nil
	}
	c.enviarCanalTexto(sala, texto)
	return nil
}

func (c *Consola) guardarBorrador(b borrador, err error) {
	if errors.Is(err, ErrSesionVencida) {
		c.mu.Lock()
		c.borrador = &b
		c.mu.Unlock()
		c.texto("El mensaje se guardó y podrá enviarlo al iniciar sesión de nuevo.")
	}
}

func (c *Consola) enviarCanalTexto(sala int, texto string) {
	m, err := c.cliente.EnviarMensaje(sala, texto)
	if err != nil {
		c.fallo(err)
		c.guardarBorrador(borrador{salaID: sala, texto: texto}, err)
		return
	}
	c.ok("Mensaje enviado a %s a las %s.", m.SalaNombre, m.EnviadoEn.Local().Format("15:04"))
}

func (c *Consola) pantallaEnviarDirecto() error {
	c.linea("")
	c.linea(" ENVIAR MENSAJE DIRECTO (0 = volver)")
	destino, volver, err := c.pedirDato("Usuario destinatario (por ejemplo jorge.mora)")
	if err != nil || volver {
		return err
	}
	c.linea(" Mensaje (máximo %d caracteres):", protocolo.MaxCaracteres)
	texto, err := c.leerLinea()
	if err != nil {
		return err
	}
	if strings.TrimSpace(texto) == "0" {
		return nil
	}
	c.enviarDirectoTexto(destino, texto)
	return nil
}

func (c *Consola) enviarDirectoTexto(destino, texto string) {
	_, err := c.cliente.EnviarDirecto(destino, texto)
	if err != nil {
		c.fallo(err)
		c.guardarBorrador(borrador{destino: destino, texto: texto}, err)
		return
	}
	c.ok("Mensaje directo enviado a %s.", destino)
}

func (c *Consola) pantallaHistorial() error {
	c.linea("")
	c.linea(" CONSULTAR HISTORIAL (0 = volver)")
	salas, err := c.cliente.ListarSalas()
	if err != nil {
		c.fallo(err)
		return nil
	}
	var partes []string
	for _, s := range salas {
		partes = append(partes, fmt.Sprintf("%d. %s", s.ID, s.Nombre))
	}
	if len(partes) > 0 {
		c.texto("Sus canales y chats: " + strings.Join(partes, ", "))
	}
	sala, volver, err := c.pedirNumero("Número de la sala")
	if err != nil || volver {
		return err
	}
	lista, err := c.cliente.PedirHistorial(sala, 100)
	if err != nil {
		c.fallo(err)
		return nil
	}
	c.linea(" HISTORIAL (últimos 100, del más antiguo al más reciente)")
	for _, m := range lista {
		c.mostrarMensaje(m, false)
	}
	c.linea(" Mensajes mostrados: %d. Escriba 0 y pulse Enter para volver.", len(lista))
	_, err = c.leerLinea()
	return err
}

func (c *Consola) pantallaSalas() error {
	c.linea("")
	c.linea(" SUS CANALES Y CHATS (0 = volver)")
	salas, err := c.cliente.ListarSalas()
	if err != nil {
		c.fallo(err)
		return nil
	}
	for _, s := range salas {
		tipo := "canal"
		if s.Tipo == "directo" {
			tipo = "chat directo"
		}
		c.linea("  %d. %-30s %s", s.ID, recortar(s.Nombre, 30), tipo)
	}
	if len(salas) == 0 {
		c.linea(" No tiene canales ni chats todavía.")
	}
	c.linea(" Escriba 0 y pulse Enter para volver.")
	_, err = c.leerLinea()
	return err
}

func (c *Consola) pantallaConectados() error {
	c.linea("")
	lista, err := c.cliente.VerConectados()
	if err != nil {
		c.fallo(err)
		return nil
	}
	c.linea(" USUARIOS CONECTADOS: %d (0 = volver)", len(lista))
	for _, u := range lista {
		c.linea("  %-30s %s", recortar(u.Nombre, 30), u.Sede)
	}
	c.linea(" Escriba 0 y pulse Enter para volver.")
	_, err = c.leerLinea()
	return err
}

func (c *Consola) pantallaCrearCanal() error {
	c.linea("")
	c.linea(" CREAR CANAL (0 = volver)")
	nombre, volver, err := c.pedirDato("Nombre del canal")
	if err != nil || volver {
		return err
	}
	s, err := c.cliente.CrearCanal(nombre)
	if err != nil {
		c.fallo(err)
		return nil
	}
	c.ok("Canal «%s» creado en el área %s con el número %d. Usted es miembro del canal.", s.Nombre, s.Area, s.ID)
	return nil
}

func (c *Consola) pantallaMiembro(agregar bool) error {
	c.linea("")
	if agregar {
		c.linea(" AGREGAR MIEMBRO (0 = volver)")
	} else {
		c.linea(" QUITAR MIEMBRO (0 = volver)")
	}
	if _, err := c.mostrarSalas("canal"); err != nil {
		c.fallo(err)
		return nil
	}
	sala, volver, err := c.pedirNumero("Número del canal")
	if err != nil || volver {
		return err
	}
	usuario, volver, err := c.pedirDato("Usuario (por ejemplo pedro.gomez)")
	if err != nil || volver {
		return err
	}
	if agregar {
		if err := c.cliente.AgregarMiembro(sala, usuario); err != nil {
			c.fallo(err)
			return nil
		}
		c.ok("%s ahora es miembro del canal %d.", usuario, sala)
		return nil
	}
	if si, err := c.confirmar("¿Confirma?"); err != nil || !si {
		return err
	}
	if err := c.cliente.QuitarMiembro(sala, usuario); err != nil {
		c.fallo(err)
		return nil
	}
	c.ok("%s ya no es miembro del canal %d.", usuario, sala)
	return nil
}

func (c *Consola) pantallaCrearCuenta() error {
	c.linea("")
	c.linea(" CREAR CUENTA (0 = volver)")
	usuario, volver, err := c.pedirDato("Usuario (por ejemplo pedro.gomez)")
	if err != nil || volver {
		return err
	}
	nombre, volver, err := c.pedirDato("Nombre completo")
	if err != nil || volver {
		return err
	}
	rol, volver, err := c.pedirDato("Rol (empleado/supervisor/ti)")
	if err != nil || volver {
		return err
	}
	area, volver, err := c.pedirDato("Área (por ejemplo Ventas)")
	if err != nil || volver {
		return err
	}
	sede, volver, err := c.pedirNumero("Sede (número; 1 = Quito, 2 = Guayaquil)")
	if err != nil || volver {
		return err
	}
	clave, err := c.pedirClave("Clave inicial (12 a 128 caracteres)")
	if err != nil {
		return err
	}
	p, err := c.cliente.CrearCuenta(usuario, nombre, clave, strings.ToLower(rol), area, sede)
	if err != nil {
		c.fallo(err)
		return nil
	}
	c.ok("Cuenta creada: %s (%s), %s, área %s, sede %s.", p.Nombre, p.Usuario, p.Rol, p.Area, p.Sede)
	c.texto("Entregue la clave a la persona en privado.")
	return nil
}

func (c *Consola) pantallaDesactivar() error {
	c.linea("")
	c.linea(" DESACTIVAR CUENTA (0 = volver)")
	usuario, volver, err := c.pedirDato("Usuario")
	if err != nil || volver {
		return err
	}
	if si, err := c.confirmar("Su conexión se cerrará. ¿Confirma?"); err != nil || !si {
		return err
	}
	if err := c.cliente.DesactivarCuenta(usuario); err != nil {
		c.fallo(err)
		return nil
	}
	c.ok("Cuenta desactivada. Su historial se conserva.")
	return nil
}

func (c *Consola) pantallaAsignarRol() error {
	c.linea("")
	c.linea(" ASIGNAR ROL (0 = volver)")
	usuario, volver, err := c.pedirDato("Usuario")
	if err != nil || volver {
		return err
	}
	rol, volver, err := c.pedirDato("Rol nuevo (empleado/supervisor/ti)")
	if err != nil || volver {
		return err
	}
	if err := c.cliente.AsignarRol(usuario, strings.ToLower(rol)); err != nil {
		c.fallo(err)
		return nil
	}
	c.ok("%s ahora es %s.", usuario, strings.ToLower(rol))
	c.texto("Deberá iniciar sesión de nuevo para usar el rol nuevo.")
	return nil
}

func (c *Consola) pantallaEstadisticas() error {
	c.linea("")
	c.linea(" ESTADÍSTICAS DE USO (0 = volver)")
	desde, volver, err := c.pedirDato("Desde (AAAA-MM-DD)")
	if err != nil || volver {
		return err
	}
	hasta, volver, err := c.pedirDato("Hasta (AAAA-MM-DD)")
	if err != nil || volver {
		return err
	}
	r, err := c.cliente.VerEstadisticas(desde, hasta)
	if err != nil {
		c.fallo(err)
		return nil
	}
	c.linea(" Mensajes por sede:     Quito %d, Guayaquil %d", r.MensajesPorSede["Quito"], r.MensajesPorSede["Guayaquil"])
	hora, maximo := -1, 0
	for h, n := range r.MensajesPorHora {
		if n > maximo || (n == maximo && h < hora) {
			hora, maximo = h, n
		}
	}
	if hora >= 0 {
		c.linea(" Hora con más mensajes: %02d:00 a %02d:00 (%d)", hora, (hora+1)%24, maximo)
	}
	c.linea(" Latencia promedio:     %.0f ms", r.LatenciaPromedioMs)
	c.linea(" Máximo de conectados:  %d", r.MaxConectados)
	c.linea(" Duración media sesión: %.1f min", r.DuracionSesionMin)
	return nil
}

// mostrarAyuda explica el uso y qué datos se guardan (aviso de privacidad).
func (c *Consola) mostrarAyuda() {
	c.linea("")
	c.linea(" AYUDA Y PRIVACIDAD")
	c.texto("Use el teclado: escriba el número de la opción y pulse Enter. En cualquier pantalla, 0 vuelve al menú.")
	c.texto("La sesión dura 15 minutos; se le avisa 2 minutos antes.")
	c.texto("Qué guardamos: su usuario, nombre, área, sede y rol, y los mensajes que envía con su fecha y hora. No guardamos su clave: solo la verifica el servicio de autenticación.")
	c.texto("Quién lee sus mensajes: solo los miembros de cada canal o chat directo. Su supervisor y TI no los leen por su cargo.")
	c.texto("Las estadísticas son por sede y por hora, sin datos de personas.")
	c.linea(" Escriba 0 y pulse Enter para volver.")
	c.leerLinea()
}
