package almacen

import (
	"context"
	"testing"
	"time"

	"chatempresarial/internal/protocolo"
)

// Un mensaje enviado a las 17:30 UTC se cuenta en la franja de las 12:00, la
// hora de Ecuador, igual que en PostgreSQL (RF-SW-02.13).
func TestEstadisticasEnHoraDeEcuador(t *testing.T) {
	ctx := context.Background()
	r := NuevoRepositorioMemoria()
	enviado := time.Date(2026, 12, 13, 17, 30, 0, 0, time.UTC)
	if err := r.GuardarMensaje(ctx, &protocolo.Mensaje{SalaID: 1, AutorID: 1, Texto: "hola", SedeOrigen: "Quito", EnviadoEn: enviado}); err != nil {
		t.Fatal(err)
	}
	res, err := r.ResumenUso(ctx, enviado.Add(-time.Hour), enviado.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if res.MensajesPorHora[12] != 1 || res.MensajesPorHora[17] != 0 {
		t.Errorf("mensajes por hora = %v; se esperaba {12: 1}", res.MensajesPorHora)
	}
}
