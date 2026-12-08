// Comando servidor: arranca el servidor de chat (WSS) de la matriz.
package main

import (
	"context"
	"crypto/tls"
	"log"
	"os"
	"os/signal"
	"syscall"

	"chatempresarial/internal/almacen"
	"chatempresarial/internal/config"
	"chatempresarial/internal/cuentas"
	"chatempresarial/internal/servidor"
	"chatempresarial/internal/sesion"
)

func main() {
	registro := log.New(os.Stdout, "[servidor] ", log.LstdFlags)
	if err := ejecutar(registro); err != nil {
		registro.Fatalf("no se pudo iniciar: %v", err)
	}
}

func ejecutar(registro *log.Logger) error {
	cfg, err := config.Cargar()
	if err != nil {
		return err
	}
	direccion, err := cfg.Requerido("CHAT_ESCUCHAR")
	if err != nil {
		return err
	}
	certFile, err := cfg.Requerido("CHAT_TLS_CERT")
	if err != nil {
		return err
	}
	keyFile, err := cfg.Requerido("CHAT_TLS_KEY")
	if err != nil {
		return err
	}
	certificado, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return err
	}
	dbURL, err := cfg.Requerido("CHAT_DB_URL")
	if err != nil {
		return err
	}
	authURL, err := cfg.Requerido("FASTAPI_URL")
	if err != nil {
		return err
	}
	ca, err := cfg.Archivo("FASTAPI_CA_FILE")
	if err != nil {
		return err
	}
	claveServicio, err := cfg.Archivo("FASTAPI_SERVICE_KEY_FILE")
	if err != nil {
		return err
	}
	publica, err := cfg.Archivo("FASTAPI_PUBLIC_KEY_FILE")
	if err != nil {
		return err
	}
	ctx, cancelar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelar()
	repo, err := almacen.AbrirPostgres(ctx, dbURL)
	if err != nil {
		return err
	}
	defer repo.Cerrar()
	auth, err := sesion.NuevoClienteAuth(authURL, ca, publica, string(claveServicio))
	if err != nil {
		return err
	}
	registro.Printf("PostgreSQL conectado; FastAPI en %s", authURL)
	s := servidor.NuevoServidor(direccion, repo, cuentas.NuevoGestorCuentas(repo), auth, registro)
	return s.Iniciar(ctx, certificado)
}
