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

// Un traslado solo se relaciona con CFDI propios del tipo que pide la guía del Anexo 20. El receptor
// no se compara: el de la factura es el cliente y el del traslado es el propio emisor.
func TestRelacionadosTraslado(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	factura, err := e.svc.Timbrar(ctx, e.entrada(t, emisor.Ingreso, "ingreso.json", "f-1"))
	if err != nil {
		t.Fatal(err)
	}
	traslado := func(llave, tipoRelacion, uuid string) Entrada {
		in := e.entrada(t, emisor.TrasladoCartaPorte, "traslado_carta_porte.json", llave)
		in.Body = bytes.Replace(in.Body, []byte(`    "Receptor": {`), []byte(`"CfdiRelacionados": [{"@TipoRelacion": "`+
			tipoRelacion+`", "CfdiRelacionado": [{"@UUID": "`+uuid+`"}]}], "Receptor": {`), 1)
		return in
	}
	const path = "CfdiRelacionados[0].CfdiRelacionado[0].@UUID"

	previo, err := e.svc.Timbrar(ctx, traslado("t-1", "05", factura.UUID))
	if err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}
	if r := e.mem.Comprobantes.M[previo.UUID].Relacionados; len(r) != 1 || r[0].TipoRelacion != "05" {
		t.Fatalf("relacionados = %+v", r)
	}
	if _, err := e.svc.Timbrar(ctx, traslado("t-2", "04", previo.UUID)); err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}
	_, err = e.svc.Timbrar(ctx, traslado("t-3", "05", previo.UUID))
	campo(t, err, path, "ingreso o egreso")
	_, err = e.svc.Timbrar(ctx, traslado("t-4", "04", factura.UUID))
	campo(t, err, path, "otro traslado")

	comp := e.mem.Comprobantes.M[factura.UUID]
	comp.RFC = "OTRO"
	e.mem.Comprobantes.M[factura.UUID] = comp
	_, err = e.svc.Timbrar(ctx, traslado("t-5", "05", factura.UUID))
	campo(t, err, path, "otro emisor")

	// Un UUID de otro PAC no se valida; una falla de lectura es 503.
	if _, err := e.svc.Timbrar(ctx, traslado("t-6", "05", uuidVector)); err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}
	e.mem.Comprobantes.FailLeer = errors.New("mongo")
	_, err = e.svc.Timbrar(ctx, traslado("t-7", "05", factura.UUID))
	tipoErr(t, err, apperr.Unavailable, "")
}
