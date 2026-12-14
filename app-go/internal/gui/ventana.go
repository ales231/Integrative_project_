package gui

import (
	"errors"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// ErrSinVentana indica que no se encontró Edge ni Chrome y se usó el navegador
// predeterminado.
var ErrSinVentana = errors.New("no se encontró Microsoft Edge ni Google Chrome; se abrió el navegador predeterminado")

// InfoRed son las direcciones que la interfaz muestra en el pie: la IP de este
// equipo y las del servidor del chat y de FastAPI (sirven de evidencia de la
// prueba en dos equipos).
type InfoRed struct {
	EsteEquipo    string `json:"este_equipo"`
	Servidor      string `json:"servidor"`
	Autenticacion string `json:"autenticacion"`
}

// NuevaInfoRed obtiene la IP con la que este equipo sale hacia el servidor.
// Usa UDP sin enviar datos: solo consulta la tabla de rutas.
func NuevaInfoRed(servidorURL, authURL string) InfoRed {
	info := InfoRed{Servidor: host(servidorURL), Autenticacion: host(authURL), EsteEquipo: "desconocida"}
	if conn, err := net.DialTimeout("udp", info.Servidor, time.Second); err == nil {
		if a, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			info.EsteEquipo = a.IP.String()
		}
		conn.Close()
	}
	return info
}

func host(direccion string) string {
	u, err := url.Parse(direccion)
	if err != nil {
		return direccion
	}
	return u.Host
}

// AbrirVentana abre la interfaz en una ventana propia de Microsoft Edge o de
// Google Chrome, sin barra de direcciones (modo --app) y con un perfil
// separado del navegador de la persona. Si no encuentra ninguno, abre el
// navegador predeterminado y devuelve ErrSinVentana.
func AbrirVentana(direccion string) error {
	if ruta := buscarNavegador(); ruta != "" {
		perfil := filepath.Join(os.TempDir(), "chat-empresarial-gui")
		if dir, err := os.UserCacheDir(); err == nil {
			perfil = filepath.Join(dir, "chat-empresarial", "ventana")
		}
		cmd := exec.Command(ruta, "--app="+direccion, "--user-data-dir="+perfil,
			"--window-size=1280,820", "--no-first-run", "--no-default-browser-check")
		if err := cmd.Start(); err == nil {
			go cmd.Wait()
			return nil
		}
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", direccion)
	case "darwin":
		cmd = exec.Command("open", direccion)
	default:
		cmd = exec.Command("xdg-open", direccion)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return ErrSinVentana
}

func buscarNavegador() string {
	var candidatos []string
	switch runtime.GOOS {
	case "windows":
		for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
			if base != "" {
				candidatos = append(candidatos,
					filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
					filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"))
			}
		}
	case "darwin":
		candidatos = []string{
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		}
	}
	for _, c := range candidatos {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	for _, nombre := range []string{"msedge", "microsoft-edge", "google-chrome", "chrome", "chromium", "chromium-browser"} {
		if ruta, err := exec.LookPath(nombre); err == nil {
			return ruta
		}
	}
	return ""
}
