package sesion

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const claveServicioPrueba = "clave-de-servicio-solo-para-pruebas-0001"

type fastapiJWT struct {
	clave    *rsa.PrivateKey
	activo   bool
	srv      *httptest.Server
	llamadas int
}

func nuevoFastAPIJWT(t *testing.T) *fastapiJWT {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fastapiJWT{clave: k, activo: true}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(f.servir))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fastapiJWT) publicaPEM() []byte {
	der, _ := x509.MarshalPKIXPublicKey(&f.clave.PublicKey)
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func (f *fastapiJWT) caPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.srv.Certificate().Raw})
}

func (f *fastapiJWT) servir(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/health":
		w.Write([]byte(`{"status":"ok"}`))
	case "/sessions/validate":
		f.llamadas++
		if r.Header.Get("X-Service-Key") != claveServicioPrueba || !f.activo {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"active": true, "id": 7, "username": "ana.perez", "role": "supervisor", "area": "Ventas"})
	default:
		http.NotFound(w, r)
	}
}

func (f *fastapiJWT) firmar(alg string, reclamos map[string]any) string {
	cab, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT"})
	cuerpo, _ := json.Marshal(reclamos)
	base := base64.RawURLEncoding.EncodeToString(cab) + "." + base64.RawURLEncoding.EncodeToString(cuerpo)
	h := sha256.Sum256([]byte(base))
	firma, _ := rsa.SignPKCS1v15(rand.Reader, f.clave, crypto.SHA256, h[:])
	return base + "." + base64.RawURLEncoding.EncodeToString(firma)
}

func reclamosValidos() map[string]any {
	ahora := time.Now().Unix()
	return map[string]any{"sub": "7", "jti": "abc", "iss": "uide-auth", "aud": "uide-chat", "iat": ahora, "exp": ahora + 900}
}

func TestValidarTokenCorrecto(t *testing.T) {
	f := nuevoFastAPIJWT(t)
	// La validación la hace el adaptador security-go de Seguridad.
	c, err := NuevoClienteAuth(f.srv.URL, f.caPEM(), f.publicaPEM(), claveServicioPrueba)
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.ValidarToken(context.Background(), f.firmar("RS256", reclamosValidos()))
	if err != nil {
		t.Fatal(err)
	}
	if s.UsuarioID != 7 || s.Usuario != "ana.perez" || s.Rol != "supervisor" || !s.Vigente(time.Now()) {
		t.Fatalf("sesión inesperada: %+v", s)
	}
}

func TestValidarTokenRechazos(t *testing.T) {
	f := nuevoFastAPIJWT(t)
	c, err := NuevoClienteAuth(f.srv.URL, f.caPEM(), f.publicaPEM(), claveServicioPrueba)
	if err != nil {
		t.Fatal(err)
	}
	cambiar := func(k string, v any) string {
		r := reclamosValidos()
		r[k] = v
		return f.firmar("RS256", r)
	}
	bueno := f.firmar("RS256", reclamosValidos())
	casos := map[string]string{
		"vacío":            "",
		"alterado (CP-06)": bueno[:len(bueno)-2] + "AA",
		"alg none":         f.firmar("none", reclamosValidos()),
		"vencido (CP-05)":  cambiar("exp", time.Now().Add(-time.Minute).Unix()),
		"emisor ajeno":     cambiar("iss", "otro"),
		"audiencia ajena":  cambiar("aud", "otro"),
		"más de 15 min":    cambiar("exp", time.Now().Add(2*time.Hour).Unix()),
		"sin jti":          cambiar("jti", ""),
		"sub inválido":     cambiar("sub", "x"),
		"tres partes no":   "a.b",
	}
	antes := f.llamadas
	for nombre, tok := range casos {
		if _, err := c.ValidarToken(context.Background(), tok); !errors.Is(err, ErrSesionInvalida) {
			t.Errorf("%s: error = %v", nombre, err)
		}
	}
	if f.llamadas != antes {
		t.Error("un token con firma o reclamos inválidos no debe llegar a FastAPI")
	}
	// Firma correcta pero sesión revocada en FastAPI.
	f.activo = false
	if _, err := c.ValidarToken(context.Background(), bueno); !errors.Is(err, ErrSesionInvalida) {
		t.Errorf("revocada: %v", err)
	}
}

func TestFastAPINoDisponible(t *testing.T) {
	f := nuevoFastAPIJWT(t)
	c, _ := NuevoClienteAuth(f.srv.URL, f.caPEM(), f.publicaPEM(), claveServicioPrueba)
	tok := f.firmar("RS256", reclamosValidos())
	f.srv.Close()
	if _, err := c.ValidarToken(context.Background(), tok); !errors.Is(err, ErrAutenticacionNoDisponible) {
		t.Fatalf("error = %v", err)
	}
}

func TestNuevoClienteAuthValidaConfiguracion(t *testing.T) {
	f := nuevoFastAPIJWT(t)
	casos := []struct {
		nombre, url, clave string
		ca                 []byte
	}{
		{"http sin TLS", strings.Replace(f.srv.URL, "https", "http", 1), claveServicioPrueba, f.caPEM()},
		{"clave de servicio corta", f.srv.URL, "corta", f.caPEM()},
		{"CA inválida", f.srv.URL, claveServicioPrueba, []byte("no es pem")},
	}
	for _, k := range casos {
		if _, err := NuevoClienteAuth(k.url, k.ca, f.publicaPEM(), k.clave); err == nil {
			t.Errorf("%s: se esperaba error", k.nombre)
		}
	}
	if _, err := NuevoClienteAuth(f.srv.URL, f.caPEM(), []byte("basura"), claveServicioPrueba); err == nil {
		t.Error("clave pública inválida aceptada")
	}
	// La clave pública es obligatoria: no se descarga de /public-key.
	if _, err := NuevoClienteAuth(f.srv.URL, f.caPEM(), nil, claveServicioPrueba); err == nil {
		t.Error("sin clave pública se esperaba error")
	}
}
