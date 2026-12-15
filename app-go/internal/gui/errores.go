package gui

import (
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"chatempresarial/internal/cliente"
)

// Clasificar traduce un error de ClienteChat al tipo de aviso que muestra la
// interfaz y al código HTTP de la respuesta local:
//
//	credenciales  contraseña o usuario incorrectos (en la pantalla de inicio)
//	sesion        la sesión venció o fue cerrada: se pide iniciar sesión
//	servicio      el servidor del chat o FastAPI no responden: «Reintentar»
//	datos         el dato no es válido o no existe (400, 404, 409, 422, 429)
//	permiso       la operación no corresponde al rol (403)
//	error         cualquier otro problema
func Clasificar(err error) (tipo, mensaje string, codigo int) {
	switch {
	case errors.Is(err, cliente.ErrCredenciales):
		return "credenciales", "Usuario o contraseña incorrectos. Revise los datos e intente de nuevo.", http.StatusUnauthorized
	case errors.Is(err, cliente.ErrSesionVencida), errors.Is(err, cliente.ErrSinSesion):
		return "sesion", "Su sesión venció. Inicie sesión de nuevo para continuar.", http.StatusUnauthorized
	case errors.Is(err, cliente.ErrAuthNoDisponible):
		return "servicio", "El servicio de autenticación (FastAPI) no responde. Intente de nuevo en unos minutos.", http.StatusServiceUnavailable
	case errors.Is(err, cliente.ErrServidorNoDisponible):
		return "servicio", "El servidor del chat no responde. Revise la red o intente de nuevo en unos minutos.", http.StatusServiceUnavailable
	}
	var es *cliente.ErrorServidor
	if errors.As(err, &es) {
		switch {
		case es.Codigo == http.StatusForbidden:
			return "permiso", frase(es.Mensaje), http.StatusForbidden
		case es.Codigo >= 500:
			return "servicio", frase(es.Mensaje), http.StatusServiceUnavailable
		default:
			return "datos", frase(es.Mensaje), http.StatusBadRequest
		}
	}
	return "error", frase(err.Error()), http.StatusInternalServerError
}

// frase pone en mayúscula la primera letra y cierra con punto los mensajes de
// ClienteChat, que están escritos para ir después de «[ERROR]» en la consola.
func frase(t string) string {
	t = strings.TrimSpace(t)
	if t == "" {
		return "No se pudo completar la operación. Intente de nuevo."
	}
	r, n := utf8.DecodeRuneInString(t)
	t = string(unicode.ToUpper(r)) + t[n:]
	if !strings.HasSuffix(t, ".") {
		t += "."
	}
	return t
}
