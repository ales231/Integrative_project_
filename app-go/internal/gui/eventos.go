package gui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// evento es un aviso que se empuja a la ventana con Server-Sent Events.
type evento struct {
	nombre string
	datos  []byte
}

// difusor reparte los eventos a las ventanas abiertas y detecta cuándo se
// cerró la última (para terminar el programa y cerrar la sesión).
type difusor struct {
	mu        sync.Mutex
	subs      map[chan evento]struct{}
	gracia    time.Duration
	temporiz  *time.Timer
	vacio     chan struct{}
	terminado bool
}

func nuevoDifusor(gracia time.Duration) *difusor {
	return &difusor{subs: map[chan evento]struct{}{}, gracia: gracia, vacio: make(chan struct{})}
}

func (d *difusor) suscribir() (chan evento, func()) {
	ch := make(chan evento, 32)
	d.mu.Lock()
	d.subs[ch] = struct{}{}
	if d.temporiz != nil {
		d.temporiz.Stop() // la ventana se recargó: no se cierra
		d.temporiz = nil
	}
	d.mu.Unlock()
	return ch, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		delete(d.subs, ch)
		if len(d.subs) == 0 && !d.terminado {
			d.temporiz = time.AfterFunc(d.gracia, d.avisarVacio)
		}
	}
}

func (d *difusor) avisarVacio() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.subs) == 0 && !d.terminado {
		d.terminado = true
		close(d.vacio)
	}
}

func (d *difusor) publicar(nombre string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for ch := range d.subs {
		select {
		case ch <- evento{nombre, b}:
		default: // ventana lenta: se descarta para no bloquear al resto
		}
	}
}

// escucharEventos mantiene abierta la conexión SSE de la ventana.
func (a *Aplicacion) escucharEventos(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Eventos no disponibles.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	ch, salir := a.eventos.suscribir()
	defer salir()
	fmt.Fprint(w, ": conectado\n\n")
	f.Flush()
	pulso := time.NewTicker(20 * time.Second)
	defer pulso.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-pulso.C:
			fmt.Fprint(w, ": pulso\n\n")
		case e := <-ch:
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.nombre, e.datos)
		}
		f.Flush()
	}
}
