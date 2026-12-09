package stamping

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

const uuidVector = "6F1C2B0E-3A4D-4E5F-8A9B-0C1D2E3F4A5B"

func conRelacionado(in Entrada, uuid string) Entrada {
	in.Body = bytes.ReplaceAll(in.Body, []byte(uuidVector), []byte(strings.ToLower(uuid)))
	return in
}

func campo(t *testing.T, err error, path, motivo string) {
	t.Helper()
	for _, f := range tipoErr(t, err, apperr.Validation, "").Fields {
		if f.Path == path && strings.Contains(f.Reason, motivo) {
			return
		}
	}
	t.Fatalf("falta %s %q en %+v", path, motivo, apperr.As(err).Fields)
}

func TestRelacionadosPropios(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	ppd, err := e.svc.Timbrar(ctx, e.entrada(t, emisor.IngresoCartaPorte, "ingreso_carta_porte.json", "f-ppd"))
	if err != nil {
		t.Fatal(err)
	}
	pue, err := e.svc.Timbrar(ctx, e.entrada(t, emisor.Ingreso, "ingreso.json", "f-pue"))
	if err != nil {
		t.Fatal(err)
	}

	// REP de una factura PPD propia: válido (el UUID en minúsculas también se encuentra).
	if _, err := e.svc.Timbrar(ctx, conRelacionado(e.entrada(t, emisor.Pago, "pago.json", "p-1"), ppd.UUID)); err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}
	// REP de una factura PUE: rechazo.
	_, err = e.svc.Timbrar(ctx, conRelacionado(e.entrada(t, emisor.Pago, "pago.json", "p-2"), pue.UUID))
	campo(t, err, "Complemento.Pagos.Pago[0].DoctoRelacionado[0].@IdDocumento", "PPD")

	// Nota de crédito de una factura propia: válida; con total mayor al original, rechazo.
	if _, err := e.svc.Timbrar(ctx, conRelacionado(e.entrada(t, emisor.Egreso, "egreso.json", "n-1"), pue.UUID)); err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}
	comp := e.mem.Comprobantes.M[pue.UUID]
	comp.Total = "100.00"
	e.mem.Comprobantes.M[pue.UUID] = comp
	_, err = e.svc.Timbrar(ctx, conRelacionado(e.entrada(t, emisor.Egreso, "egreso.json", "n-2"), pue.UUID))
	campo(t, err, "@Total", "excede")

	// Otro emisor y otro receptor.
	comp.RFC, comp.ReceptorRFC = "OTRO", "XAXX010101000"
	e.mem.Comprobantes.M[pue.UUID] = comp
	_, err = e.svc.Timbrar(ctx, conRelacionado(e.entrada(t, emisor.Egreso, "egreso.json", "n-3"), pue.UUID))
	campo(t, err, "CfdiRelacionados[0].CfdiRelacionado[0].@UUID", "otro emisor")
	campo(t, err, "CfdiRelacionados[0].CfdiRelacionado[0].@UUID", "otro receptor")

	// Un UUID desconocido (de otro PAC) no se valida.
	if _, err := e.svc.Timbrar(ctx, e.entrada(t, emisor.Egreso, "egreso.json", "n-4")); err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}

	// Falla de lectura: 503, no un rechazo.
	e.mem.Comprobantes.FailLeer = errors.New("mongo")
	_, err = e.svc.Timbrar(ctx, e.entrada(t, emisor.Egreso, "egreso.json", "n-5"))
	tipoErr(t, err, apperr.Unavailable, "")
	_, err = e.svc.Timbrar(ctx, e.entrada(t, emisor.Pago, "pago.json", "p-3"))
	tipoErr(t, err, apperr.Unavailable, "")
}
