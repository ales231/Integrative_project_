// Comando semilla: crea los usuarios de prueba ficticios (FastAPI + perfil del
// chat) y los canales de ejemplo, usando las mismas operaciones del cliente.
// Necesita el servidor y FastAPI en marcha y la cuenta inicial de TI.
//
//	SEMILLA_TI_CLAVE=... SEMILLA_CLAVE=... go run ./cmd/semilla
package main

import (
	"errors"
	"fmt"
	"os"

	"chatempresarial/internal/cliente"
	"chatempresarial/internal/config"
	"chatempresarial/internal/protocolo"
)

type usuarioPrueba struct {
	usuario, nombre, rol, area string
	sede                       int
}

// Usuarios ficticios del plan de pruebas (dominio de prueba, sin personas reales).
var usuarios = []usuarioPrueba{
	{"ana.perez", "Ana Pérez", "supervisor", "Ventas", 2},
	{"jorge.mora", "Jorge Mora", "empleado", "Ventas", 1},
	{"diego.leon", "Diego León", "empleado", "Ventas", 2},
	{"sofia.vera", "Sofía Vera", "supervisor", "Soporte", 1},
	{"pedro.gomez", "Pedro Gómez", "empleado", "Soporte", 2},
}

func main() {
	if err := ejecutar(); err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] %v\n", err)
		os.Exit(1)
	}
}

func nuevoCliente(cfg *config.Config) (*cliente.ClienteChat, error) {
	srv, err := cfg.Requerido("CHAT_SERVIDOR_URL")
	if err != nil {
		return nil, err
	}
	auth, err := cfg.Requerido("FASTAPI_URL")
	if err != nil {
		return nil, err
	}
	ca, err := cfg.Archivo("CHAT_CA_FILE")
	if err != nil {
		return nil, err
	}
	return cliente.NuevoClienteChat(srv, auth, ca)
}

func entrar(cfg *config.Config, usuario, clave string) (*cliente.ClienteChat, error) {
	c, err := nuevoCliente(cfg)
	if err != nil {
		return nil, err
	}
	if err := c.IniciarSesion(usuario, clave); err != nil {
		return nil, fmt.Errorf("%s: %w", usuario, err)
	}
	return c, c.Conectar()
}

func ejecutar() error {
	cfg, err := config.Cargar()
	if err != nil {
		return err
	}
	tiUsuario := cfg.Texto("SEMILLA_TI_USUARIO")
	if tiUsuario == "" {
		tiUsuario = "carla.ruiz"
	}
	tiClave, err := cfg.Requerido("SEMILLA_TI_CLAVE")
	if err != nil {
		return err
	}
	clave, err := cfg.Requerido("SEMILLA_CLAVE")
	if err != nil {
		return err
	}
	ti, err := entrar(cfg, tiUsuario, tiClave)
	if err != nil {
		return err
	}
	defer ti.Desconectar()
	yo := ti.Perfil()
	if _, err := ti.RegistrarPerfil(protocolo.Perfil{ID: yo.ID, Usuario: yo.Usuario, Nombre: "Carla Ruiz",
		Rol: "ti", Area: "TI", SedeID: 1}); err != nil {
		return fmt.Errorf("perfil de TI: %w", err)
	}
	fmt.Printf("[OK] perfil de %s (TI, Quito)\n", yo.Usuario)
	var conflicto *cliente.ErrorServidor
	for _, u := range usuarios {
		p, err := ti.CrearCuenta(u.usuario, u.nombre, clave, u.rol, u.area, u.sede)
		switch {
		case err == nil:
			fmt.Printf("[OK] %s creado (ID %d, %s, %s, %s)\n", p.Usuario, p.ID, p.Rol, p.Area, p.Sede)
		case errors.As(err, &conflicto) && conflicto.Codigo == 409:
			fmt.Printf("[OK] %s ya existía\n", u.usuario)
		default:
			return fmt.Errorf("%s: %w", u.usuario, err)
		}
	}
	canales := []struct {
		supervisor, canal string
		miembros          []string
	}{
		{"ana.perez", "Ventas", []string{"jorge.mora", "diego.leon"}},
		{"sofia.vera", "Soporte-GYE", []string{"pedro.gomez"}},
	}
	for _, cn := range canales {
		sup, err := entrar(cfg, cn.supervisor, clave)
		if err != nil {
			return err
		}
		sala, err := sup.CrearCanal(cn.canal)
		if errors.As(err, &conflicto) && conflicto.Codigo == 409 {
			fmt.Printf("[OK] canal %s ya existía\n", cn.canal)
			sup.Desconectar()
			continue
		} else if err != nil {
			sup.Desconectar()
			return err
		}
		for _, m := range cn.miembros {
			if err := sup.AgregarMiembro(sala.ID, m); err != nil {
				sup.Desconectar()
				return fmt.Errorf("agregar %s a %s: %w", m, cn.canal, err)
			}
		}
		fmt.Printf("[OK] canal %s (número %d) con %v\n", sala.Nombre, sala.ID, cn.miembros)
		sup.Desconectar()
	}
	return nil
}
