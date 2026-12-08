package servidor

import (
	"sync"
	"time"
)

// limitador cuenta los mensajes de cada cuenta en una ventana de un minuto.
type limitador struct {
	mu      sync.Mutex
	maximo  int
	ventana time.Duration
	eventos map[int][]time.Time
}

func nuevoLimitador(maximo int, ventana time.Duration) *limitador {
	return &limitador{maximo: maximo, ventana: ventana, eventos: map[int][]time.Time{}}
}

// permitir registra un mensaje y devuelve false si la cuenta superó el máximo.
func (l *limitador) permitir(usuarioID int, ahora time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	lista := l.eventos[usuarioID]
	i := 0
	for i < len(lista) && ahora.Sub(lista[i]) >= l.ventana {
		i++
	}
	lista = lista[i:]
	if len(lista) >= l.maximo {
		l.eventos[usuarioID] = lista
		return false
	}
	l.eventos[usuarioID] = append(lista, ahora)
	return true
}
