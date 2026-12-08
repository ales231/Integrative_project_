// Comando cliente: cliente de consola del chat empresarial.
package main

import (
	"fmt"
	"os"

	"chatempresarial/internal/cliente"
	"chatempresarial/internal/config"
)

func main() {
	if err := ejecutar(); err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
		os.Exit(1)
	}
}

func ejecutar() error {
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
	c, err := cliente.NuevoClienteChat(servidorURL, authURL, ca)
	if err != nil {
		return err
	}
	return cliente.NuevaConsola(c, os.Stdin, os.Stdout).Ejecutar()
}
