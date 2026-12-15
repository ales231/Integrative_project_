// Comando carga ejecuta las pruebas de rendimiento del plan (CP-27, CP-28 y
// CP-33) contra el servidor y FastAPI reales. Usa solo cuentas ficticias que
// crea con la cuenta de TI y respeta las cuotas de FastAPI (30 inicios de
// sesión por minuto por IP) y del chat (30 mensajes por minuto por cuenta).
//
//	go run ./pruebas/carga -prueba cp27
//	go run ./pruebas/carga -prueba cp33 -duracion 10m
//	go run ./pruebas/carga -prueba cp28 -duracion 2h
//
// Lee CHAT_SERVIDOR_URL, FASTAPI_URL y CHAT_CA_FILE del .env, y además
// CARGA_TI_USUARIO, CARGA_TI_CLAVE y CARGA_CLAVE (clave de las cuentas de carga).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"chatempresarial/internal/cliente"
	"chatempresarial/internal/config"
)

var (
	servidorURL, authURL string
	ca                   []byte
	claveCarga           string
	sedeEmisores         = 2
	ultimoLogin          time.Time
	muLogin              sync.Mutex
)

// pausaLogin deja al menos 2,1 s entre inicios de sesión (menos de 30 por minuto).
func pausaLogin() {
	muLogin.Lock()
	defer muLogin.Unlock()
	if espera := 2100*time.Millisecond - time.Since(ultimoLogin); espera > 0 {
		time.Sleep(espera)
	}
	ultimoLogin = time.Now()
}

func entrar(usuario, clave string) (*cliente.ClienteChat, error) {
	c, err := cliente.NuevoClienteChat(servidorURL, authURL, ca)
	if err != nil {
		return nil, err
	}
	pausaLogin()
	if err := c.IniciarSesion(usuario, clave); err != nil {
		return nil, fmt.Errorf("%s: %w", usuario, err)
	}
	return c, c.Conectar()
}

// otraConexion abre una conexión más con el mismo token (máximo 5 por cuenta).
func otraConexion(c *cliente.ClienteChat) (*cliente.ClienteChat, error) {
	n, err := cliente.NuevoClienteChat(servidorURL, authURL, ca)
	if err != nil {
		return nil, err
	}
	n.FijarToken(c.Token())
	return n, n.Conectar()
}

// preparar crea (si faltan) la supervisora de carga, n cuentas de envío y una
// receptora en Quito, y un canal con todas ellas. Devuelve el ID del canal.
func preparar(prefijo string, n int, tiUsuario, tiClave string) (int, error) {
	ti, err := entrar(tiUsuario, tiClave)
	if err != nil {
		return 0, err
	}
	defer ti.Desconectar()
	crear := func(usuario, rol string, sede int) error {
		_, err := ti.CrearCuenta(usuario, "Cuenta de carga "+usuario, claveCarga, rol, "Carga", sede)
		var es *cliente.ErrorServidor
		if errors.As(err, &es) && es.Codigo == 409 {
			return nil
		}
		return err
	}
	sup := prefijo + ".sup"
	if err := crear(sup, "supervisor", 1); err != nil {
		return 0, err
	}
	if err := crear(prefijo+".quito", "empleado", 1); err != nil {
		return 0, err
	}
	for i := 1; i <= n; i++ {
		if err := crear(fmt.Sprintf("%s.%02d", prefijo, i), "empleado", sedeEmisores); err != nil {
			return 0, err
		}
	}
	s, err := entrar(sup, claveCarga)
	if err != nil {
		return 0, err
	}
	defer s.Desconectar()
	nombre := "Carga-" + prefijo
	sala, err := s.CrearCanal(nombre)
	if err != nil {
		salas, err2 := s.ListarSalas()
		if err2 != nil {
			return 0, err
		}
		for _, x := range salas {
			if x.Nombre == nombre {
				sala = x
			}
		}
		if sala.ID == 0 {
			return 0, err
		}
	}
	miembros := append([]string{prefijo + ".quito"}, func() []string {
		var l []string
		for i := 1; i <= n; i++ {
			l = append(l, fmt.Sprintf("%s.%02d", prefijo, i))
		}
		return l
	}()...)
	for _, m := range miembros {
		err := s.AgregarMiembro(sala.ID, m)
		var es *cliente.ErrorServidor
		if err != nil && !(errors.As(err, &es) && es.Codigo == 400) {
			return 0, err
		}
	}
	return sala.ID, nil
}

func percentil(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	i := int(p*float64(len(s))+0.999999) - 1
	if i < 0 {
		i = 0
	}
	return s[i]
}

// texto arma un mensaje de 50 caracteres con el número y la hora de envío.
func texto(n int, t time.Time) string {
	base := fmt.Sprintf("CP %06d %d ", n, t.UnixNano())
	return base + strings.Repeat("x", 50-len(base))
}

func leerTexto(t string) (int, time.Time, bool) {
	p := strings.Fields(t)
	if len(p) < 3 || p[0] != "CP" {
		return 0, time.Time{}, false
	}
	n, e1 := strconv.Atoi(p[1])
	ns, e2 := strconv.ParseInt(p[2], 10, 64)
	return n, time.Unix(0, ns), e1 == nil && e2 == nil
}

type resultado map[string]any

func guardar(nombre string, r resultado) {
	b, _ := json.MarshalIndent(r, "", "  ")
	fmt.Println(string(b))
	if nombre != "" {
		os.WriteFile(nombre, b, 0o644)
	}
}

// cp27: 1000 mensajes desde Guayaquil a una receptora en Quito, repartidos
// entre n cuentas (cada una por debajo de 30 por minuto); luego 20 historiales.
func cp27(prefijo string, n, total int, salidaJSON string) {
	sala, err := preparar(prefijo, n, os.Getenv("CARGA_TI_USUARIO"), os.Getenv("CARGA_TI_CLAVE"))
	if err != nil {
		log.Fatal(err)
	}
	receptora, err := entrar(prefijo+".quito", claveCarga)
	if err != nil {
		log.Fatal(err)
	}
	var emisores []*cliente.ClienteChat
	for i := 1; i <= n; i++ {
		c, err := entrar(fmt.Sprintf("%s.%02d", prefijo, i), claveCarga)
		if err != nil {
			log.Fatal(err)
		}
		emisores = append(emisores, c)
	}
	var mu sync.Mutex
	latencias := map[int]float64{}
	listo := make(chan struct{})
	go func() {
		for m := range receptora.RecibirMensajes() {
			if k, t, ok := leerTexto(m.Texto); ok {
				mu.Lock()
				latencias[k] = float64(time.Since(t).Microseconds()) / 1000
				if len(latencias) == total {
					close(listo)
				}
				mu.Unlock()
			}
		}
	}()
	log.Printf("CP-27: %d emisores, %d mensajes al canal %d", n, total, sala)
	inicio := time.Now()
	var confirmados, rechazados int64
	var wg sync.WaitGroup
	porCuenta := (total + n - 1) / n
	intervalo := 60 * time.Second / time.Duration(porCuenta+1) // < 30 por minuto
	for i, c := range emisores {
		wg.Add(1)
		go func(i int, c *cliente.ClienteChat) {
			defer wg.Done()
			time.Sleep(time.Duration(i) * intervalo / time.Duration(n))
			for j := 0; j < porCuenta; j++ {
				k := i*porCuenta + j
				if k >= total {
					return
				}
				if _, err := c.EnviarMensaje(sala, texto(k, time.Now())); err != nil {
					atomic.AddInt64(&rechazados, 1)
					log.Printf("envío %d: %v", k, err)
				} else {
					atomic.AddInt64(&confirmados, 1)
				}
				time.Sleep(intervalo)
			}
		}(i, c)
	}
	wg.Wait()
	select {
	case <-listo:
	case <-time.After(10 * time.Second):
	}
	duracion := time.Since(inicio)
	mu.Lock()
	var lista []float64
	for _, v := range latencias {
		lista = append(lista, v)
	}
	mu.Unlock()
	var hist []float64
	var maxHist int
	for i := 0; i < 20; i++ {
		t0 := time.Now()
		l, err := receptora.PedirHistorial(sala, 100)
		if err != nil {
			log.Fatal(err)
		}
		hist = append(hist, float64(time.Since(t0).Microseconds())/1000)
		if len(l) > maxHist {
			maxHist = len(l)
		}
	}
	hist20 := 0
	for _, h := range hist {
		if h <= 2000 {
			hist20++
		}
	}
	guardar(salidaJSON, resultado{
		"prueba": "CP-27", "inicio": inicio.Format(time.RFC3339), "duracion_s": duracion.Seconds(),
		"emisores": n, "enviados": total, "confirmados": confirmados, "rechazados": rechazados,
		"recibidos": len(lista), "latencia_p50_ms": percentil(lista, .50), "latencia_p95_ms": percentil(lista, .95),
		"latencia_max_ms": percentil(lista, 1), "umbral_p95_ms": 500,
		"historial_p95_ms": percentil(hist, .95), "historial_max_ms": percentil(hist, 1),
		"historiales_en_2s": fmt.Sprintf("%d de 20", hist20), "mensajes_por_historial": maxHist,
	})
	for _, c := range append(emisores, receptora) {
		c.Desconectar()
	}
}

// cp33: n cuentas x 3 conexiones (135 en total), cada conexión envía un
// mensaje cada 10 s durante la duración indicada.
func cp33(prefijo string, n, porCuenta int, duracion time.Duration, salidaJSON string) {
	sala, err := preparar(prefijo, n, os.Getenv("CARGA_TI_USUARIO"), os.Getenv("CARGA_TI_CLAVE"))
	if err != nil {
		log.Fatal(err)
	}
	receptora, err := entrar(prefijo+".quito", claveCarga)
	if err != nil {
		log.Fatal(err)
	}
	var conexiones []*cliente.ClienteChat
	for i := 1; i <= n; i++ {
		c, err := entrar(fmt.Sprintf("%s.%02d", prefijo, i), claveCarga)
		if err != nil {
			log.Fatal(err)
		}
		conexiones = append(conexiones, c)
		for j := 1; j < porCuenta; j++ {
			o, err := otraConexion(c)
			if err != nil {
				log.Fatal(err)
			}
			conexiones = append(conexiones, o)
		}
	}
	var cierres int64
	for _, c := range conexiones {
		go func(c *cliente.ClienteChat) {
			for {
				select {
				case <-c.RecibirMensajes():
				case a := <-c.Avisos():
					atomic.AddInt64(&cierres, 1)
					log.Printf("aviso: %s %s", a.Tipo, a.Mensaje)
				}
			}
		}(c)
	}
	var mu sync.Mutex
	recibidos := map[int]bool{}
	go func() {
		for m := range receptora.RecibirMensajes() {
			if k, _, ok := leerTexto(m.Texto); ok {
				mu.Lock()
				recibidos[k] = true
				mu.Unlock()
			}
		}
	}()
	log.Printf("CP-33: %d conexiones (%d cuentas) durante %v", len(conexiones), n, duracion)
	var siguiente, confirmados, fallidos int64
	fin := time.Now().Add(duracion)
	var wg sync.WaitGroup
	for i, c := range conexiones {
		wg.Add(1)
		go func(i int, c *cliente.ClienteChat) {
			defer wg.Done()
			time.Sleep(time.Duration(i) * 10 * time.Second / time.Duration(len(conexiones)))
			for time.Now().Before(fin) {
				k := int(atomic.AddInt64(&siguiente, 1))
				if _, err := c.EnviarMensaje(sala, texto(k, time.Now())); err != nil {
					atomic.AddInt64(&fallidos, 1)
					log.Printf("envío %d: %v", k, err)
				} else {
					atomic.AddInt64(&confirmados, 1)
				}
				time.Sleep(10 * time.Second)
			}
		}(i, c)
	}
	wg.Wait()
	time.Sleep(3 * time.Second)
	mu.Lock()
	n_rec := len(recibidos)
	mu.Unlock()
	enviados := atomic.LoadInt64(&siguiente)
	guardar(salidaJSON, resultado{
		"prueba": "CP-33", "conexiones": len(conexiones), "cuentas": n, "duracion": duracion.String(),
		"intentos": enviados, "confirmados": confirmados, "fallidos": fallidos,
		"recibidos_en_quito": n_rec, "entregados_pct": 100 * float64(n_rec) / float64(enviados),
		"cierres_por_error": cierres,
	})
	for _, c := range conexiones {
		c.Desconectar()
	}
	receptora.Desconectar()
}

// cp28: una sonda pide la lista de conectados cada 60 s; se reconecta sola
// si el servidor se reinicia e inicia sesión de nuevo cuando vence el token.
func cp28(usuario, clave string, duracion time.Duration, salidaJSON string) {
	var c *cliente.ClienteChat
	conectar := func() error {
		var err error
		c, err = entrar(usuario, clave)
		return err
	}
	if err := conectar(); err != nil {
		log.Fatal(err)
	}
	var ok, fallos, reconexiones int
	var eventos []string
	sondas := int(duracion / time.Minute)
	for i := 1; i <= sondas; i++ {
		if time.Until(c.VenceEn()) < 90*time.Second {
			c.Desconectar()
			if err := conectar(); err != nil {
				eventos = append(eventos, time.Now().Format("15:04:05")+" nuevo inicio de sesión falló: "+err.Error())
			}
		}
		t0 := time.Now()
		_, err := c.VerConectados()
		if err != nil {
			t1 := time.Now()
			r := c.Reconectar(nil)
			if r == nil {
				reconexiones++
				_, err = c.VerConectados()
				eventos = append(eventos, fmt.Sprintf("%s caída detectada; reconectado en %.1f s sin pedir la clave",
					t1.Format("15:04:05"), time.Since(t1).Seconds()))
			} else {
				eventos = append(eventos, t1.Format("15:04:05")+" reconexión falló: "+r.Error())
				conectar()
			}
		}
		if err == nil {
			ok++
		} else {
			fallos++
		}
		log.Printf("sonda %d/%d: %v (%v)", i, sondas, err == nil, time.Since(t0))
		if i < sondas {
			time.Sleep(time.Minute - time.Since(t0))
		}
	}
	guardar(salidaJSON, resultado{"prueba": "CP-28", "sondas": sondas, "correctas": ok, "fallidas": fallos,
		"reconexiones": reconexiones, "eventos": eventos})
	c.Desconectar()
}

func main() {
	prueba := flag.String("prueba", "cp27", "cp27, cp33 o cp28")
	prefijo := flag.String("prefijo", "carga", "prefijo de las cuentas de carga")
	cuentas := flag.Int("cuentas", 0, "número de cuentas emisoras (0 = según la prueba)")
	duracion := flag.Duration("duracion", 10*time.Minute, "duración (cp33, cp28)")
	salida := flag.String("salida", "", "archivo JSON con el resultado")
	flag.IntVar(&sedeEmisores, "sede", 2, "sede de las cuentas emisoras (CP-33: una sede nueva sin cambiar código)")
	flag.Parse()
	cfg, err := config.Cargar()
	if err != nil {
		log.Fatal(err)
	}
	if servidorURL, err = cfg.Requerido("CHAT_SERVIDOR_URL"); err != nil {
		log.Fatal(err)
	}
	if authURL, err = cfg.Requerido("FASTAPI_URL"); err != nil {
		log.Fatal(err)
	}
	if ca, err = cfg.Archivo("CHAT_CA_FILE"); err != nil {
		log.Fatal(err)
	}
	for _, v := range []string{"CARGA_TI_USUARIO", "CARGA_TI_CLAVE", "CARGA_CLAVE"} {
		if cfg.Texto(v) == "" {
			log.Fatalf("falta la variable %s", v)
		}
		os.Setenv(v, cfg.Texto(v))
	}
	claveCarga = cfg.Texto("CARGA_CLAVE")
	switch *prueba {
	case "cp27":
		if *cuentas == 0 {
			*cuentas = 40
		}
		cp27(*prefijo, *cuentas, 1000, *salida)
	case "cp33":
		if *cuentas == 0 {
			*cuentas = 45
		}
		cp33(*prefijo, *cuentas, 3, *duracion, *salida)
	case "cp28":
		cp28(*prefijo+".quito", claveCarga, *duracion, *salida)
	default:
		log.Fatal("prueba desconocida")
	}
}
