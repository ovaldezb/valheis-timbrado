// Package catalog define el puerto de lectura de los catálogos del SAT y las reglas que dependen de
// ellos. Los datos viven en MongoDB (colecciones `catalogos` y `catalogos_meta`) y los carga la
// Lambda de catálogos (spec 005).
package catalog

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
	"github.com/ovaldezb/valheis-timbrado/internal/sat"
)

// Nombres de catálogos usados por el sistema.
const (
	RegimenFiscal = "c_RegimenFiscal"
	CodigoPostal  = "c_CodigoPostal"
	ClaveProdServ = "c_ClaveProdServ"
	ClaveUnidad   = "c_ClaveUnidad"
	ObjetoImp     = "c_ObjetoImp"
	Impuesto      = "c_Impuesto"
	TipoFactor    = "c_TipoFactor"
	TasaOCuota    = "c_TasaOCuota"

	// Timbrado (spec 002). Claves compuestas: c_Estado "<pais>:<estado>", c_Municipio
	// "<estado>:<municipio>", c_Localidad "<estado>:<localidad>", c_Colonia "<cp>:<colonia>".
	Moneda            = "c_Moneda"
	FormaPago         = "c_FormaPago"
	MetodoPago        = "c_MetodoPago"
	UsoCFDI           = "c_UsoCFDI"
	Exportacion       = "c_Exportacion"
	TipoRelacion      = "c_TipoRelacion"
	Periodicidad      = "c_Periodicidad"
	Meses             = "c_Meses"
	Pais              = "c_Pais"
	Estado            = "c_Estado"
	Municipio         = "c_Municipio"
	Localidad         = "c_Localidad"
	Colonia           = "c_Colonia"
	ClaveUnidadPeso   = "c_ClaveUnidadPeso"
	ClaveProdServCP   = "c_ClaveProdServCP"
	MaterialPeligroso = "c_MaterialPeligroso"
	TipoEmbalaje      = "c_TipoEmbalaje"
	TipoPermiso       = "c_TipoPermiso"
	ConfigAutotransp  = "c_ConfigAutotransporte"
	SubTipoRem        = "c_SubTipoRem"
	FiguraTransporte  = "c_FiguraTransporte"
	CveTransporte     = "c_CveTransporte"
	RegimenAduanero   = "c_RegimenAduanero"
	ParteTransporte   = "c_ParteTransporte"
	DocumentoAduanero = "c_DocumentoAduanero"

	// Nómina 1.2 (spec 004). ClaveEntFed usa c_Estado con la clave compuesta "MEX:<estado>".
	TipoNomina       = "c_TipoNomina"
	TipoContrato     = "c_TipoContrato"
	TipoJornada      = "c_TipoJornada"
	TipoRegimen      = "c_TipoRegimen"
	RiesgoPuesto     = "c_RiesgoPuesto"
	PeriodicidadPago = "c_PeriodicidadPago"
	Banco            = "c_Banco"
	TipoPercepcion   = "c_TipoPercepcion"
	TipoDeduccion    = "c_TipoDeduccion"
	TipoOtroPago     = "c_TipoOtroPago"
	TipoIncapacidad  = "c_TipoIncapacidad"
	TipoHoras        = "c_TipoHoras"
	OrigenRecurso    = "c_OrigenRecurso"
)

// Entry es un renglón de un catálogo.
type Entry struct {
	Catalogo      string            `bson:"catalogo"`
	Clave         string            `bson:"clave"`
	Descripcion   string            `bson:"descripcion"`
	Attrs         map[string]string `bson:"attrs"`
	VigenciaDesde string            `bson:"vigencia_desde"`
	VigenciaHasta string            `bson:"vigencia_hasta"`
}

// Reader lee catálogos. Loaded indica si el catálogo fue cargado en el ambiente; Get devuelve
// false si la clave no existe.
type Reader interface {
	Loaded(ctx context.Context, catalogo string) (bool, error)
	Get(ctx context.Context, catalogo, clave string) (Entry, bool, error)
	List(ctx context.Context, catalogo string) ([]Entry, error)
}

func unavailable(catalogo string, err error) error {
	if err != nil {
		return apperr.Wrap(apperr.Unavailable, "catalog_unavailable",
			"No se pudo consultar el catálogo "+catalogo, err)
	}
	return apperr.New(apperr.Unavailable, "catalog_unavailable",
		"El catálogo "+catalogo+" no está cargado en este ambiente")
}

// Lookup devuelve el renglón de la clave. Falla cerrado: si el catálogo no está cargado, es un
// error Unavailable (nunca se acepta un dato sin validarlo).
func Lookup(ctx context.Context, r Reader, catalogo, clave string) (Entry, bool, error) {
	loaded, err := r.Loaded(ctx, catalogo)
	if err != nil || !loaded {
		return Entry{}, false, unavailable(catalogo, err)
	}
	e, ok, err := r.Get(ctx, catalogo, clave)
	if err != nil {
		return Entry{}, false, unavailable(catalogo, err)
	}
	return e, ok, nil
}

// RegimenAplica indica si el régimen fiscal aplica al tipo de persona (columnas "Física" y
// "Moral" del catálogo).
func RegimenAplica(e Entry, persona sat.Persona) bool {
	key := "moral"
	if persona == sat.Fisica {
		key = "fisica"
	}
	v := e.Attrs[key]
	return v == "Sí" || v == "Si" || v == "SI" || v == "SÍ"
}

// impuestoNombre traduce c_Impuesto al nombre que usa c_TasaOCuota.
var impuestoNombre = map[string]string{"001": "ISR", "002": "IVA", "003": "IEPS"}

func si(v string) bool { return v == "Sí" || v == "Si" || v == "SI" || v == "SÍ" }

// Si indica si un atributo "Sí"/"No" del catálogo es afirmativo.
func Si(v string) bool { return si(v) }

// TasaValida indica si `tasa` existe en c_TasaOCuota para el impuesto (clave c_Impuesto), el tipo
// de factor (Tasa o Cuota) y el tipo (traslado o retención). Renglón "Fijo": la tasa es igual al
// valor máximo; "Rango": entre el mínimo y el máximo.
func TasaValida(ctx context.Context, r Reader, impuesto, factor string, retencion bool, tasa money.Decimal) (bool, error) {
	loaded, err := r.Loaded(ctx, TasaOCuota)
	if err != nil || !loaded {
		return false, unavailable(TasaOCuota, err)
	}
	rows, err := r.List(ctx, TasaOCuota)
	if err != nil {
		return false, unavailable(TasaOCuota, err)
	}
	nombre := impuestoNombre[impuesto]
	for _, row := range rows {
		a := row.Attrs
		if a["impuesto"] != nombre || a["factor"] != factor {
			continue
		}
		if (retencion && !si(a["retencion"])) || (!retencion && !si(a["traslado"])) {
			continue
		}
		maxV, err := money.Parse(a["valor_maximo"])
		if err != nil {
			continue
		}
		if a["rango_o_fijo"] == "Fijo" {
			if tasa.Equal(maxV) {
				return true, nil
			}
			continue
		}
		minV, err := money.Parse(a["valor_minimo"])
		if err != nil {
			continue
		}
		if tasa.Cmp(minV) >= 0 && tasa.Cmp(maxV) <= 0 {
			return true, nil
		}
	}
	return false, nil
}

// Cached envuelve un Reader con caché en memoria: los catálogos cambian pocas veces al año.
type Cached struct {
	inner Reader
	ttl   time.Duration
	clock func() time.Time

	mu     sync.Mutex
	loaded map[string]cacheItem[bool]
	lists  map[string]cacheItem[[]Entry]
	gets   map[string]cacheItem[getResult]
}

type cacheItem[T any] struct {
	v       T
	expires time.Time
}

type getResult struct {
	e  Entry
	ok bool
}

// NewCached crea la caché. clock puede ser nil.
func NewCached(inner Reader, ttl time.Duration, clock func() time.Time) *Cached {
	if clock == nil {
		clock = time.Now
	}
	return &Cached{inner: inner, ttl: ttl, clock: clock, loaded: map[string]cacheItem[bool]{},
		lists: map[string]cacheItem[[]Entry]{}, gets: map[string]cacheItem[getResult]{}}
}

func cachedCall[T any](c *Cached, m map[string]cacheItem[T], key string, load func() (T, error)) (T, error) {
	now := c.clock()
	c.mu.Lock()
	if it, ok := m[key]; ok && now.Before(it.expires) {
		c.mu.Unlock()
		return it.v, nil
	}
	c.mu.Unlock()
	v, err := load()
	if err != nil {
		return v, err
	}
	c.mu.Lock()
	m[key] = cacheItem[T]{v: v, expires: now.Add(c.ttl)}
	c.mu.Unlock()
	return v, nil
}

// Loaded implementa Reader. Solo cachea el resultado positivo, para que una carga nueva se vea
// de inmediato.
func (c *Cached) Loaded(ctx context.Context, catalogo string) (bool, error) {
	v, err := cachedCall(c, c.loaded, catalogo, func() (bool, error) {
		ok, err := c.inner.Loaded(ctx, catalogo)
		if err == nil && !ok {
			return false, errNotLoaded
		}
		return ok, err
	})
	if err == errNotLoaded {
		return false, nil
	}
	return v, err
}

var errNotLoaded = fmt.Errorf("no cargado")

// Get implementa Reader.
func (c *Cached) Get(ctx context.Context, catalogo, clave string) (Entry, bool, error) {
	r, err := cachedCall(c, c.gets, catalogo+":"+clave, func() (getResult, error) {
		e, ok, err := c.inner.Get(ctx, catalogo, clave)
		return getResult{e, ok}, err
	})
	return r.e, r.ok, err
}

// List implementa Reader.
func (c *Cached) List(ctx context.Context, catalogo string) ([]Entry, error) {
	return cachedCall(c, c.lists, catalogo, func() ([]Entry, error) { return c.inner.List(ctx, catalogo) })
}
