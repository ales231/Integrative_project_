package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCargarArchivoYPrioridadDelEntorno(t *testing.T) {
	dir := t.TempDir()
	ruta := filepath.Join(dir, "servidor.env")
	os.WriteFile(filepath.Join(dir, "ca.pem"), []byte("contenido"), 0o600)
	os.WriteFile(ruta, []byte("# comentario\nCHAT_ESCUCHAR=0.0.0.0:8443\nFASTAPI_URL=\"https://192.0.2.10:8000\"\nCA="+filepath.Join(dir, "ca.pem")+"\n"), 0o600)
	t.Setenv("CHAT_CONFIG", ruta)
	t.Setenv("FASTAPI_URL", "https://10.0.0.5:8000")
	c, err := Cargar()
	if err != nil {
		t.Fatal(err)
	}
	if c.Texto("CHAT_ESCUCHAR") != "0.0.0.0:8443" {
		t.Error("no leyó el archivo")
	}
	if c.Texto("FASTAPI_URL") != "https://10.0.0.5:8000" {
		t.Error("el entorno debe tener prioridad")
	}
	if b, err := c.Archivo("CA"); err != nil || string(b) != "contenido" {
		t.Errorf("Archivo: %v", err)
	}
	if _, err := c.Requerido("NO_EXISTE"); err == nil || !strings.Contains(err.Error(), ".env.example") {
		t.Errorf("mensaje de error poco claro: %v", err)
	}
}

func TestCargarErrores(t *testing.T) {
	t.Setenv("CHAT_CONFIG", filepath.Join(t.TempDir(), "no-existe.env"))
	if _, err := Cargar(); err == nil {
		t.Error("CHAT_CONFIG apunta a un archivo inexistente: debe fallar")
	}
	dir := t.TempDir()
	malo := filepath.Join(dir, "malo.env")
	os.WriteFile(malo, []byte("SIN_IGUAL\n"), 0o600)
	t.Setenv("CHAT_CONFIG", malo)
	if _, err := Cargar(); err == nil {
		t.Error("línea sin '=' aceptada")
	}
	t.Setenv("CHAT_CONFIG", "")
	os.Unsetenv("CHAT_CONFIG")
	actual, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(actual)
	if _, err := Cargar(); err != nil {
		t.Errorf("sin .env no debe fallar: %v", err)
	}
}
