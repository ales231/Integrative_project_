// Package config lee la configuración desde variables de entorno o desde un
// archivo .env. Las direcciones y rutas nunca se escriben en el código.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Config guarda los valores leídos. Se consulta con Texto o Requerido.
type Config struct {
	valores map[string]string
}

// Cargar lee el archivo indicado en CHAT_CONFIG o, si no existe esa variable,
// el archivo .env del directorio actual (si está). Las variables de entorno
// tienen prioridad sobre el archivo.
func Cargar() (*Config, error) {
	c := &Config{valores: map[string]string{}}
	ruta := os.Getenv("CHAT_CONFIG")
	obligatorio := ruta != ""
	if ruta == "" {
		ruta = ".env"
	}
	if err := c.leerArchivo(ruta); err != nil {
		if obligatorio || !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("no se pudo leer la configuración %s: %w", ruta, err)
		}
	}
	return c, nil
}

func (c *Config) leerArchivo(ruta string) error {
	f, err := os.Open(ruta)
	if err != nil {
		return err
	}
	defer f.Close()
	lector := bufio.NewScanner(f)
	n := 0
	for lector.Scan() {
		n++
		linea := strings.TrimSpace(lector.Text())
		if linea == "" || strings.HasPrefix(linea, "#") {
			continue
		}
		clave, valor, ok := strings.Cut(linea, "=")
		if !ok {
			return fmt.Errorf("línea %d sin '='", n)
		}
		c.valores[strings.TrimSpace(clave)] = strings.Trim(strings.TrimSpace(valor), `"'`)
	}
	return lector.Err()
}

// Texto devuelve la variable de entorno o el valor del archivo; "" si no existe.
func (c *Config) Texto(clave string) string {
	if v, ok := os.LookupEnv(clave); ok {
		return v
	}
	return c.valores[clave]
}

// Requerido devuelve el valor o un error que dice qué variable falta.
func (c *Config) Requerido(clave string) (string, error) {
	v := c.Texto(clave)
	if v == "" {
		return "", fmt.Errorf("falta la variable %s (defínala en el entorno o en el archivo .env; vea .env.example)", clave)
	}
	return v, nil
}

// Archivo lee el contenido del archivo cuya ruta está en la variable indicada.
func (c *Config) Archivo(clave string) ([]byte, error) {
	ruta, err := c.Requerido(clave)
	if err != nil {
		return nil, err
	}
	datos, err := os.ReadFile(ruta)
	if err != nil {
		return nil, fmt.Errorf("%s: no se pudo leer %s: %w", clave, ruta, err)
	}
	return datos, nil
}
