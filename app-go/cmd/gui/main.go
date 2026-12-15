// Comando gui: interfaz gráfica del chat empresarial.
//
// Usa la misma configuración que el cliente de consola (CHAT_SERVIDOR_URL,
// FASTAPI_URL y CHAT_CA_FILE), levanta la interfaz solo en 127.0.0.1 y la abre
// en una ventana de Edge o Chrome. Al cerrar la ventana se cierra la sesión.
package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"chatempresarial/internal/cliente"
	"chatempresarial/internal/config"
	"chatempresarial/internal/gui"
)

func main() {
	if err := ejecutar(); err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
		os.Exit(1)
	}
}

func ejecutar() error {
	sinVentana := flag.Bool("sin-ventana", false, "no abre la ventana; muestra la dirección para abrirla a mano")
	flag.Parse()

	cfg, err := config.Cargar()
	if err != nil {
		return err
	}
	servidorURL, err := cfg.Requerido("CHAT_SERVIDOR_URL")
	if err != nil {
		return err
	}
	authURL, err := cfg.Requerido("FASTAPI_URL")
	if err != nil {
		return err
	}
	ca, err := cfg.Archivo("CHAT_CA_FILE")
	if err != nil {
		return err
	}
	// Se valida la configuración antes de abrir la ventana.
	if _, err := cliente.NuevoClienteChat(servidorURL, authURL, ca); err != nil {
		return err
	}
	fabrica := func() (*cliente.ClienteChat, error) { return cliente.NuevoClienteChat(servidorURL, authURL, ca) }

	app, err := gui.NuevaAplicacion(fabrica, gui.NuevaInfoRed(servidorURL, authURL))
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("no se pudo abrir la interfaz local: %w", err)
	}
	entrada := app.Preparar(ln)
	srv := &http.Server{Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)

	fmt.Printf("Interfaz gráfica del chat empresarial en %s\n", ln.Addr())
	fmt.Printf("Servidor: %s · Autenticación: %s\n", servidorURL, authURL)
	if *sinVentana {
		fmt.Println("Abra esta dirección en Edge o Chrome (no la comparta):", entrada)
	} else if err := gui.AbrirVentana(entrada); err != nil {
		fmt.Println("[AVISO]", err)
		if !errors.Is(err, gui.ErrSinVentana) {
			fmt.Println("Abra esta dirección en Edge o Chrome (no la comparta):", entrada)
		}
	}
	fmt.Println("Cierre la ventana o pulse Ctrl+C para salir.")

	senal := make(chan os.Signal, 1)
	signal.Notify(senal, os.Interrupt, syscall.SIGTERM)
	select {
	case <-senal:
	case <-app.Cerrada():
		fmt.Println("La ventana se cerró.")
	}
	app.Cerrar()
	srv.Close()
	fmt.Println("Sesión cerrada. Hasta luego.")
	return nil
}
