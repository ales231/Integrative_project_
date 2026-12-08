package sesion

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	security "uide/security"
)

const esperaMaxima = 5 * time.Second

// ClienteAuth adapta el módulo security-go de Seguridad (security.Client) a la
// interfaz Autenticador del chat. No implementa otra validación: la firma
// RS256, el emisor, la audiencia, la duración y la revocación las comprueba
// security.Client.Validate (POST /sessions/validate con Bearer y X-Service-Key).
type ClienteAuth struct {
	adaptador *security.Client
	baseURL   string
	http      *http.Client
}

// NuevoClienteAuth recibe el contenido de la CA, de la clave pública y de la
// clave de servicio; el arranque (cmd/servidor) los lee de archivos protegidos.
func NuevoClienteAuth(baseURL string, caPEM, clavePublicaPEM []byte, claveServicio string) (*ClienteAuth, error) {
	adaptador, err := security.New(baseURL, clavePublicaPEM, caPEM, strings.TrimSpace(claveServicio))
	if err != nil {
		return nil, errors.New("configuración de FastAPI no válida: revise FASTAPI_URL (https://), la CA, la clave pública RSA y la clave de servicio (mínimo 32 caracteres)")
	}
	clienteHTTP, err := NuevoClienteHTTPS(caPEM)
	if err != nil {
		return nil, err
	}
	return &ClienteAuth{adaptador: adaptador, baseURL: strings.TrimRight(baseURL, "/"), http: clienteHTTP}, nil
}

// NuevoClienteHTTPS crea un cliente HTTP que solo confía en la CA indicada.
func NuevoClienteHTTPS(caPEM []byte) (*http.Client, error) {
	grupo := x509.NewCertPool()
	if !grupo.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("el archivo de la CA no contiene un certificado válido")
	}
	return &http.Client{
		Timeout:   esperaMaxima,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: grupo, MinVersion: tls.VersionTLS12}},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

// ValidarToken llama a security.Client.Validate. Si falla, la sesión se deniega
// siempre; solo se distingue el motivo para el mensaje que verá la persona
// (FastAPI caído o sesión no válida). Nunca hay autorización por falta de
// respuesta.
func (c *ClienteAuth) ValidarToken(ctx context.Context, token string) (Sesion, error) {
	u, err := c.adaptador.Validate(ctx, token)
	if err != nil {
		if !c.disponible(ctx) {
			return Sesion{}, ErrAutenticacionNoDisponible
		}
		return Sesion{}, ErrSesionInvalida
	}
	vence, err := vencimiento(token)
	if err != nil {
		return Sesion{}, ErrSesionInvalida
	}
	return Sesion{UsuarioID: u.ID, Usuario: u.Username, Rol: u.Role, Area: u.Area, VenceEn: vence}, nil
}

// disponible consulta GET /health solo para elegir el mensaje de error.
func (c *ClienteAuth) disponible(ctx context.Context) bool {
	ctx, cancelar := context.WithTimeout(ctx, 2*time.Second)
	defer cancelar()
	pet, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := c.http.Do(pet)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// vencimiento lee el campo exp de un token que security.Client ya validó; se
// usa para avisar 2 minutos antes y para cerrar la conexión al vencer.
func vencimiento(token string) (time.Time, error) {
	partes := strings.Split(token, ".")
	if len(partes) != 3 {
		return time.Time{}, ErrSesionInvalida
	}
	cuerpo, err := base64.RawURLEncoding.DecodeString(partes[1])
	if err != nil {
		return time.Time{}, err
	}
	var r struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(cuerpo, &r); err != nil || r.Exp <= 0 {
		return time.Time{}, ErrSesionInvalida
	}
	return time.Unix(r.Exp, 0), nil
}
