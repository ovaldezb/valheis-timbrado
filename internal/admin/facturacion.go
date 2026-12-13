package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
	"github.com/ovaldezb/valheis-timbrado/internal/tenancy"
)

// IVAPorOmision es la tasa de IVA de una tarifa que no la indica.
var IVAPorOmision = money.MustParse("0.160000")

var (
	precioMaximo = money.MustParse("1000")
	uno          = money.MustParse("1")
)

// TarifaInput es el cuerpo de PUT /v1/admin/tenants/{id}/tarifas.
type TarifaInput struct {
	VigenteDesde   string         `json:"vigente_desde"`
	PrecioUnitario *money.Decimal `json:"precio_unitario"`
	IVATasa        *money.Decimal `json:"iva_tasa"`
}

// TarifaAplicada es la tarifa con la que se calculó un estado de cuenta.
type TarifaAplicada struct {
	VigenteDesde   string `json:"vigente_desde"`
	PrecioUnitario string `json:"precio_unitario"`
	IVATasa        string `json:"iva_tasa"`
}

// CuentaTenant es el renglón de un tenant en el estado de cuenta.
type CuentaTenant struct {
	TenantID string             `json:"tenant_id"`
	Nombre   string             `json:"nombre"`
	Timbres  int64              `json:"timbres"`
	Tarifa   *TarifaAplicada    `json:"tarifa"`
	Subtotal string             `json:"subtotal"`
	IVA      string             `json:"iva"`
	Total    string             `json:"total"`
	Avisos   []string           `json:"avisos"`
	Desglose []ConteoFacturable `json:"desglose"`
}

// Totales del estado de cuenta.
type Totales struct {
	Timbres  int64  `json:"timbres"`
	Subtotal string `json:"subtotal"`
	IVA      string `json:"iva"`
	Total    string `json:"total"`
}

// Conciliacion compara lo facturable contra lo que descontó el PAC (FR-010).
type Conciliacion struct {
	Facturables   int64  `json:"facturables"`
	ConsumidosPAC *int64 `json:"consumidos_pac"`
	Diferencia    *int64 `json:"diferencia"`
	Lecturas      string `json:"lecturas"`
	Nota          string `json:"nota"`
}

// EstadoCuenta es la facturación de un mes.
type EstadoCuenta struct {
	Periodo      string         `json:"periodo"`
	Desde        time.Time      `json:"desde"`
	Hasta        time.Time      `json:"hasta"`
	Moneda       string         `json:"moneda"`
	Tenants      []CuentaTenant `json:"tenants"`
	Totales      Totales        `json:"totales"`
	Conciliacion *Conciliacion  `json:"conciliacion,omitempty"`
}

// VistaFacturacion es la respuesta de GET /v1/admin/facturacion/{periodo}.
type VistaFacturacion struct {
	EstadoCuenta
	Cierre      *CierreInfo `json:"cierre"`
	Diferencias []string    `json:"diferencias"`
	CalculadoAt time.Time   `json:"calculado_at"`
}

// CierreInfo resume un mes cerrado.
type CierreInfo struct {
	CerradoAt time.Time `json:"cerrado_at"`
	Actor     string    `json:"actor,omitempty"`
	SHA256    string    `json:"sha256,omitempty"`
}

// GuardarTarifa fija el precio por timbre de un tenant a partir de un mes (FR-007).
func (s *Service) GuardarTarifa(ctx context.Context, a Actor, tenantID string, in TarifaInput) (Tarifa, error) {
	if !tenancy.TenantIDPattern.MatchString(tenantID) {
		return Tarifa{}, apperr.New(apperr.NotFound, "not_found", "El tenant no existe")
	}
	var fs apperr.Fields
	if _, _, err := RangoPeriodo(in.VigenteDesde); err != nil {
		fs.Add("vigente_desde", "formato inválido", "AAAA-MM")
	}
	if p := in.PrecioUnitario; p == nil || p.Sign() <= 0 || p.Scale() > 6 || p.Cmp(precioMaximo) > 0 {
		fs.Add("precio_unitario", "debe ser mayor que 0, hasta 1000 y con máximo 6 decimales", "\"1.20\"")
	}
	iva := IVAPorOmision
	if in.IVATasa != nil {
		iva = *in.IVATasa
		if iva.Sign() < 0 || iva.Cmp(uno) > 0 || iva.Scale() > 6 {
			fs.Add("iva_tasa", "debe estar entre 0 y 1 con máximo 6 decimales", "\"0.160000\"")
		}
	}
	if err := fs.Err(); err != nil {
		return Tarifa{}, err
	}
	if _, err := s.Tenants.Get(ctx, tenantID); err != nil {
		return Tarifa{}, repoErr(err, "El tenant")
	}
	switch _, err := s.Cortes.Obtener(ctx, in.VigenteDesde); {
	case err == nil:
		return Tarifa{}, apperr.New(apperr.Conflict, "periodo_cerrado",
			"El mes "+in.VigenteDesde+" ya está cerrado; la tarifa debe empezar en un mes abierto")
	case !errors.Is(err, ErrNotFound):
		return Tarifa{}, repoErr(err, "El cierre")
	}
	antes, err := s.Tarifas.Listar(ctx, tenantID)
	if err != nil {
		return Tarifa{}, repoErr(err, "La tarifa")
	}
	t := Tarifa{TenantID: tenantID, VigenteDesde: in.VigenteDesde, PrecioUnitario: *in.PrecioUnitario,
		IVATasa: iva, Actor: a.ARN, CreatedAt: s.now()}
	if err := s.Tarifas.Guardar(ctx, t); err != nil {
		return Tarifa{}, repoErr(err, "La tarifa")
	}
	var previa *Tarifa
	for i := range antes {
		if antes[i].VigenteDesde == t.VigenteDesde {
			previa = &antes[i]
		}
	}
	s.record(ctx, a, "tarifa.set", "tenant/"+tenantID+"/tarifa/"+t.VigenteDesde, "ok", previa, t)
	return t, nil
}

// ListarTarifas devuelve las tarifas de un tenant, de la más reciente a la más antigua.
func (s *Service) ListarTarifas(ctx context.Context, tenantID string) ([]Tarifa, error) {
	if _, err := s.Tenants.Get(ctx, tenantID); err != nil {
		return nil, repoErr(err, "El tenant")
	}
	ts, err := s.Tarifas.Listar(ctx, tenantID)
	if err != nil {
		return nil, repoErr(err, "La tarifa")
	}
	if ts == nil {
		ts = []Tarifa{}
	}
	return ts, nil
}

// tarifaVigente es la tarifa más reciente con vigente_desde ≤ periodo.
func tarifaVigente(ts []Tarifa, periodo string) *Tarifa {
	var mejor *Tarifa
	for i := range ts {
		if ts[i].VigenteDesde <= periodo && (mejor == nil || ts[i].VigenteDesde > mejor.VigenteDesde) {
			mejor = &ts[i]
		}
	}
	return mejor
}

// Importe calcula subtotal, IVA y total de una cantidad de timbres (FR-008).
func Importe(cantidad int64, precio, iva money.Decimal) (subtotal, impuesto, total money.Decimal) {
	subtotal = money.FromInt(cantidad).Mul(precio).Round(2)
	impuesto = subtotal.Mul(iva).Round(2)
	return subtotal, impuesto, subtotal.Add(impuesto)
}

// calcular arma el estado de cuenta del mes con los datos de hoy.
func (s *Service) calcular(ctx context.Context, periodo string) (EstadoCuenta, error) {
	desde, hasta, err := RangoPeriodo(periodo)
	if err != nil {
		return EstadoCuenta{}, err
	}
	conteos, err := s.Eventos.Facturables(ctx, desde, hasta)
	if err != nil {
		return EstadoCuenta{}, repoErr(err, "La bitácora")
	}
	tarifas, err := s.Tarifas.Todas(ctx)
	if err != nil {
		return EstadoCuenta{}, repoErr(err, "La tarifa")
	}
	porTenant := map[string][]Tarifa{}
	for _, t := range tarifas {
		porTenant[t.TenantID] = append(porTenant[t.TenantID], t)
	}
	cuentas := map[string]*CuentaTenant{}
	for _, c := range conteos {
		ct := cuentas[c.TenantID]
		if ct == nil {
			ct = &CuentaTenant{TenantID: c.TenantID, Avisos: []string{}}
			cuentas[c.TenantID] = ct
		}
		ct.Timbres += c.Cantidad
		ct.Desglose = append(ct.Desglose, c)
	}
	ec := EstadoCuenta{Periodo: periodo, Desde: desde, Hasta: hasta, Moneda: "MXN", Tenants: []CuentaTenant{}}
	sub, iva, tot := money.FromInt(0), money.FromInt(0), money.FromInt(0)
	ids := make([]string, 0, len(cuentas))
	for id := range cuentas {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		ct := cuentas[id]
		if t, err := s.Tenants.Get(ctx, id); err == nil {
			ct.Nombre = t.Name
		}
		sort.Slice(ct.Desglose, func(i, j int) bool {
			a, b := ct.Desglose[i], ct.Desglose[j]
			return a.Emisor < b.Emisor || (a.Emisor == b.Emisor && a.Tipo < b.Tipo)
		})
		cero := money.FromInt(0).StringFixed(2)
		ct.Subtotal, ct.IVA, ct.Total = cero, cero, cero
		if t := tarifaVigente(porTenant[id], periodo); t != nil {
			st, im, to := Importe(ct.Timbres, t.PrecioUnitario, t.IVATasa)
			ct.Tarifa = &TarifaAplicada{VigenteDesde: t.VigenteDesde, PrecioUnitario: t.PrecioUnitario.String(),
				IVATasa: t.IVATasa.StringFixed(6)}
			ct.Subtotal, ct.IVA, ct.Total = st.StringFixed(2), im.StringFixed(2), to.StringFixed(2)
			sub, iva, tot = sub.Add(st), iva.Add(im), tot.Add(to)
		} else {
			ct.Avisos = append(ct.Avisos, "sin_tarifa")
		}
		ec.Totales.Timbres += ct.Timbres
		ec.Tenants = append(ec.Tenants, *ct)
	}
	ec.Totales.Subtotal, ec.Totales.IVA, ec.Totales.Total = sub.StringFixed(2), iva.StringFixed(2), tot.StringFixed(2)
	ec.Conciliacion, err = s.conciliar(ctx, desde, hasta, ec.Totales.Timbres)
	return ec, err
}

// conciliar compara los timbres facturables contra el consumo del PAC según las lecturas de saldo.
func (s *Service) conciliar(ctx context.Context, desde, hasta time.Time, facturables int64) (*Conciliacion, error) {
	c := &Conciliacion{Facturables: facturables}
	primera, ultima, err := s.Saldos.Extremos(ctx, desde, hasta)
	if err != nil {
		return nil, repoErr(err, "El saldo")
	}
	switch {
	case primera == nil || ultima == nil || !ultima.At.After(primera.At):
		c.Nota = "Sin lecturas de saldo suficientes en el mes (la función vigia lee el saldo cada hora)."
	case primera.Ilimitado || ultima.Ilimitado:
		c.Nota = "La cuenta del PAC es ilimitada: no hay consumo que conciliar."
	case ultima.Usados < primera.Usados || (primera.Usados == 0 && ultima.Usados == 0):
		c.Nota = "El PAC no reporta timbres usados consistentes; revisa el saldo en SW."
	default:
		consumidos := ultima.Usados - primera.Usados
		dif := consumidos - facturables
		c.ConsumidosPAC, c.Diferencia = &consumidos, &dif
		c.Nota = "Consumo entre la primera y la última lectura del mes; los bordes pueden diferir hasta una hora."
	}
	if primera != nil && ultima != nil {
		c.Lecturas = primera.At.Format(time.RFC3339) + " – " + ultima.At.Format(time.RFC3339)
	}
	return c, nil
}

// Facturacion devuelve el estado de cuenta de un mes; si está cerrado, el guardado con sus
// diferencias contra el cálculo de hoy (FR-009).
func (s *Service) Facturacion(ctx context.Context, periodo string) (VistaFacturacion, error) {
	vivo, err := s.calcular(ctx, periodo)
	if err != nil {
		return VistaFacturacion{}, err
	}
	v := VistaFacturacion{EstadoCuenta: vivo, Diferencias: []string{}, CalculadoAt: s.now()}
	corte, err := s.Cortes.Obtener(ctx, periodo)
	switch {
	case errors.Is(err, ErrNotFound):
		return v, nil
	case err != nil:
		return VistaFacturacion{}, repoErr(err, "El cierre")
	}
	v.EstadoCuenta = corte.Estado
	v.EstadoCuenta.Conciliacion = vivo.Conciliacion
	v.Cierre = &CierreInfo{CerradoAt: corte.CerradoAt, Actor: corte.Actor, SHA256: corte.SHA256}
	v.Diferencias = diferencias(corte.Estado, vivo)
	return v, nil
}

// FacturacionDe es la cuenta de un solo tenant, para su administrador: sin otros tenants, sin
// conciliación con el PAC y sin quién cerró el mes.
func (s *Service) FacturacionDe(ctx context.Context, periodo, tenantID string) (VistaFacturacion, error) {
	v, err := s.Facturacion(ctx, periodo)
	if err != nil {
		return VistaFacturacion{}, err
	}
	cero := money.FromInt(0).StringFixed(2)
	todas := v.Tenants
	v.Tenants, v.Conciliacion, v.Diferencias = []CuentaTenant{}, nil, []string{}
	v.Totales = Totales{Subtotal: cero, IVA: cero, Total: cero}
	for _, c := range todas {
		if c.TenantID == tenantID {
			v.Tenants = append(v.Tenants, c)
			v.Totales = Totales{Timbres: c.Timbres, Subtotal: c.Subtotal, IVA: c.IVA, Total: c.Total}
		}
	}
	if v.Cierre != nil {
		v.Cierre = &CierreInfo{CerradoAt: v.Cierre.CerradoAt}
	}
	return v, nil
}

// diferencias describe qué cambió entre lo cerrado y lo calculado hoy, por tenant.
func diferencias(cerrado, vivo EstadoCuenta) []string {
	out := []string{}
	antes := map[string]CuentaTenant{}
	for _, c := range cerrado.Tenants {
		antes[c.TenantID] = c
	}
	for _, c := range vivo.Tenants {
		a, ok := antes[c.TenantID]
		delete(antes, c.TenantID)
		if !ok {
			out = append(out, fmt.Sprintf("%s: no estaba en el cierre; hoy tiene %d timbres", c.TenantID, c.Timbres))
		} else if a.Timbres != c.Timbres {
			out = append(out, fmt.Sprintf("%s: %d timbres al cerrar, %d hoy", c.TenantID, a.Timbres, c.Timbres))
		}
	}
	for id, a := range antes {
		out = append(out, fmt.Sprintf("%s: tenía %d timbres al cerrar y hoy no tiene", id, a.Timbres))
	}
	sort.Strings(out)
	return out
}

// Huella es el SHA-256 del estado de cuenta en JSON (sin la conciliación, que cambia con las lecturas).
func Huella(ec EstadoCuenta) (string, error) {
	ec.Conciliacion = nil
	b, err := json.Marshal(ec)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

// CerrarPeriodo guarda el estado de cuenta de un mes vencido, una sola vez (FR-009).
func (s *Service) CerrarPeriodo(ctx context.Context, a Actor, periodo string) (Corte, error) {
	if _, _, err := RangoPeriodo(periodo); err != nil {
		return Corte{}, err
	}
	if periodo >= PeriodoDe(s.now()) {
		return Corte{}, apperr.New(apperr.Validation, "periodo_abierto", "Solo se pueden cerrar meses ya vencidos",
			apperr.Field{Path: "periodo", Reason: "el mes no ha terminado", Expected: "un mes anterior al actual"})
	}
	ec, err := s.calcular(ctx, periodo)
	if err != nil {
		return Corte{}, err
	}
	ec.Conciliacion = nil
	h, err := Huella(ec)
	if err != nil {
		return Corte{}, apperr.Wrap(apperr.Internal, "internal_error", "Error interno", err)
	}
	c := Corte{Periodo: periodo, Estado: ec, SHA256: h, Actor: a.ARN, CerradoAt: s.now()}
	if err := s.Cortes.Crear(ctx, c); err != nil {
		if errors.Is(err, ErrExists) {
			return Corte{}, apperr.New(apperr.Conflict, "periodo_cerrado", "El mes "+periodo+" ya está cerrado")
		}
		return Corte{}, repoErr(err, "El cierre")
	}
	s.record(ctx, a, "facturacion.cierre", "facturacion/"+periodo, "ok", nil,
		map[string]any{"sha256": h, "timbres": ec.Totales.Timbres, "total": ec.Totales.Total})
	return c, nil
}

// DetalleFacturable recorre los timbres facturables de un tenant en el mes, para el CSV.
func (s *Service) DetalleFacturable(ctx context.Context, periodo, tenantID string, fn func(stamping.Evento) error) error {
	desde, hasta, err := RangoPeriodo(periodo)
	if err != nil {
		return err
	}
	if _, err := s.Tenants.Get(ctx, tenantID); err != nil {
		return repoErr(err, "El tenant")
	}
	if err := s.Eventos.DetalleFacturable(ctx, tenantID, desde, hasta, fn); err != nil {
		return repoErr(err, "La bitácora")
	}
	return nil
}

// RegistrarSaldo lee el saldo del PAC, lo guarda y publica la métrica (función vigia, FR-010).
func (s *Service) RegistrarSaldo(ctx context.Context) (LecturaSaldo, error) {
	b, err := s.Pac.Balance(ctx)
	if err != nil {
		return LecturaSaldo{}, err
	}
	l := LecturaSaldo{At: s.now(), Disponibles: b.Disponibles, Usados: b.Usados, Ilimitado: b.Ilimitado}
	if s.SaldoMetricas != nil && !b.Ilimitado {
		s.SaldoMetricas.Saldo(b.Disponibles)
	}
	if err := s.Saldos.Registrar(ctx, l); err != nil {
		return l, repoErr(err, "El saldo")
	}
	return l, nil
}
