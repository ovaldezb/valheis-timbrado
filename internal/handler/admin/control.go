package admin

// Rutas del control de operación y facturación (spec 007).

import (
	"bytes"
	"encoding/csv"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	core "github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// MaxFilasCSV acota el detalle para no rebasar el límite de respuesta de Lambda (6 MB).
const MaxFilasCSV = 25000

var errDemasiadas = errors.New("detalle demasiado grande")

func rango(r *http.Request) (desde, hasta time.Time, err error) {
	d, err := timeParam(r, "from")
	if err != nil {
		return desde, hasta, err
	}
	a, err := timeParam(r, "to")
	if err != nil {
		return desde, hasta, err
	}
	if d == nil || a == nil {
		return desde, hasta, apperr.Invalid("from", "from y to son obligatorios", "RFC 3339")
	}
	return *d, *a, nil
}

// filtro acota una consulta a lo que la sesión alcanza. El administrador de un cliente siempre
// consulta su tenant, pida lo que pida (FR-001).
func filtro(r *http.Request) core.Filtro {
	q := r.URL.Query()
	f := core.Filtro{TenantID: q.Get("tenant"), Emisor: strings.ToUpper(q.Get("emisor"))}
	if ses := sesion(r); !ses.Global() {
		f.TenantID = ses.TenantID
	}
	return f
}

func (h *Handler) resumenOperacion(w http.ResponseWriter, r *http.Request) error {
	desde, hasta, err := rango(r)
	if err != nil {
		return err
	}
	res, err := h.Svc.ResumenOperacion(r.Context(), filtro(r), desde, hasta)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, res)
}

func (h *Handler) tendencia(w http.ResponseWriter, r *http.Request) error {
	desde, hasta, err := rango(r)
	if err != nil {
		return err
	}
	por := core.Granularidad(r.URL.Query().Get("por"))
	if por == "" {
		por = core.PorDia
	}
	t, err := h.Svc.Tendencia(r.Context(), filtro(r), desde, hasta, por)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, t)
}

func (h *Handler) buscarEventos(w http.ResponseWriter, r *http.Request) error {
	p, err := page(r)
	if err != nil {
		return err
	}
	q, alcance := r.URL.Query(), filtro(r)
	f := core.FiltroEventos{TenantID: alcance.TenantID, Emisor: alcance.Emisor, Evento: q.Get("evento"),
		Responsable: q.Get("responsable"), Codigo: q.Get("codigo"), UUID: strings.ToUpper(q.Get("uuid")),
		CorrelationID: q.Get("correlation_id"), Llave: q.Get("llave"), Referencia: q.Get("referencia"), Operacion: q.Get("operacion"), Page: p}
	if f.Desde, err = timeParam(r, "from"); err != nil {
		return err
	}
	if f.Hasta, err = timeParam(r, "to"); err != nil {
		return err
	}
	items, next, err := h.Svc.BuscarEventos(r.Context(), f)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, paged(items, next))
}

func (h *Handler) listarTarifas(w http.ResponseWriter, r *http.Request) error {
	ts, err := h.Svc.ListarTarifas(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, paged(ts, ""))
}

func (h *Handler) guardarTarifa(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[core.TarifaInput](r)
	if err != nil {
		return err
	}
	t, err := h.Svc.GuardarTarifa(r.Context(), actor(r), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, t)
}

func (h *Handler) facturacion(w http.ResponseWriter, r *http.Request) error {
	var v core.VistaFacturacion
	var err error
	if ses := sesion(r); ses.Global() {
		v, err = h.Svc.Facturacion(r.Context(), r.PathValue("periodo"))
	} else {
		v, err = h.Svc.FacturacionDe(r.Context(), r.PathValue("periodo"), ses.TenantID)
	}
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, v)
}

func (h *Handler) cerrarPeriodo(w http.ResponseWriter, r *http.Request) error {
	c, err := h.Svc.CerrarPeriodo(r.Context(), actor(r), r.PathValue("periodo"))
	if err != nil {
		return err
	}
	return ok(w, http.StatusCreated, c)
}

// celda evita la inyección de fórmulas al abrir el CSV en una hoja de cálculo.
func celda(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// detalleCSV es un renglón por timbre facturable, para que el cliente concilie (historia 4).
func (h *Handler) detalleCSV(w http.ResponseWriter, r *http.Request) error {
	periodo, tenant := r.PathValue("periodo"), r.PathValue("id")
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF}) // BOM: Excel abre el UTF-8 sin acentos rotos
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"fecha_timbrado", "uuid", "rfc_emisor", "tipo", "serie", "folio", "rfc_receptor", "total", "moneda", "token", "correlation_id", "idempotency_key", "referencia"})
	filas := 0
	err := h.Svc.DetalleFacturable(r.Context(), periodo, tenant, func(e stamping.Evento) error {
		if filas++; filas > MaxFilasCSV {
			return errDemasiadas
		}
		folio := ""
		if e.Folio > 0 {
			folio = strconv.FormatInt(e.Folio, 10)
		}
		fecha := ""
		if e.TimbradaAt != nil {
			fecha = e.TimbradaAt.In(core.ZonaFacturacion).Format("2006-01-02 15:04:05")
		}
		return cw.Write([]string{fecha, e.UUID, e.RFCEmisor, e.Tipo, celda(e.Serie), folio, e.RFCReceptor,
			celda(e.Total), e.Moneda, e.TokenLast4, e.CorrelationID, celda(e.Llave), celda(e.Referencia)})
	})
	if errors.Is(err, errDemasiadas) {
		return apperr.New(apperr.Validation, "detalle_muy_grande",
			"El detalle excede "+strconv.Itoa(MaxFilasCSV)+" timbres; solicítalo a soporte por partes")
	}
	if err != nil {
		return err
	}
	cw.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="timbres-`+tenant+`-`+periodo+`.csv"`)
	w.WriteHeader(http.StatusOK)
	_, err = w.Write(buf.Bytes())
	return err
}
