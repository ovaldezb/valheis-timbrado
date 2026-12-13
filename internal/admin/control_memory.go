package admin

// Dobles en memoria de los puertos de la spec 007. Las agregaciones reales (MongoDB) tienen sus
// propias pruebas de integración; estas reproducen las mismas reglas para probar el servicio.

import (
	"context"
	"slices"
	"sort"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// MemEventos implementa EventosRepo sobre una lista de eventos.
type MemEventos struct {
	E    []stamping.Evento
	Fail error
}

func facturable(e stamping.Evento) bool {
	return e.Estatus == stamping.EstatusExito && e.TimbradaAt != nil &&
		(e.Evento == stamping.EvTimbrado || e.Evento == stamping.EvPendienteResuelto)
}

func (f Filtro) incluye(e stamping.Evento) bool {
	return (f.TenantID == "" || f.TenantID == e.TenantID) && (f.Emisor == "" || f.Emisor == e.RFCEmisor)
}

func enRango(t time.Time, desde, hasta time.Time) bool { return !t.Before(desde) && t.Before(hasta) }

func (r *MemEventos) Buscar(_ context.Context, f FiltroEventos) ([]stamping.Evento, string, error) {
	if r.Fail != nil {
		return nil, "", r.Fail
	}
	var out []stamping.Evento
	for _, e := range r.E {
		code := ""
		if e.Error != nil {
			code = e.Error.Codigo
		}
		switch {
		case f.TenantID != "" && e.TenantID != f.TenantID,
			f.Emisor != "" && e.RFCEmisor != f.Emisor,
			f.Evento != "" && e.Evento != f.Evento,
			f.Responsable != "" && e.Responsable != f.Responsable,
			f.Codigo != "" && code != f.Codigo,
			f.UUID != "" && e.UUID != f.UUID,
			f.CorrelationID != "" && e.CorrelationID != f.CorrelationID,
			f.Llave != "" && e.Llave != f.Llave,
			f.Referencia != "" && e.Referencia != f.Referencia,
			f.Operacion == OperacionTimbrado && e.Operacion != "",
			f.Operacion != "" && f.Operacion != OperacionTimbrado && e.Operacion != f.Operacion,
			f.Desde != nil && e.SolicitadaAt.Before(*f.Desde),
			f.Hasta != nil && !e.SolicitadaAt.Before(*f.Hasta):
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].SolicitadaAt.After(out[j].SolicitadaAt) })
	if len(out) > f.Limit {
		return out[:f.Limit], "mas", nil
	}
	return out, "", nil
}

func (r *MemEventos) Resumen(_ context.Context, f Filtro, desde, hasta time.Time) (ResumenOperacion, error) {
	if r.Fail != nil {
		return ResumenOperacion{}, r.Fail
	}
	res := ResumenOperacion{PorResponsable: map[string]int64{}}
	errs := map[string]*ErrorFrecuente{}
	tenants := map[string]*UsoTenant{}
	var lat []int64
	for _, e := range r.E {
		if !enRango(e.SolicitadaAt, desde, hasta) || !f.incluye(e) {
			continue
		}
		if e.Operacion != "" {
			res.Cancelaciones.Sumar(e.Evento, 1)
			continue
		}
		u := tenants[e.TenantID]
		if u == nil {
			u = &UsoTenant{TenantID: e.TenantID}
			tenants[e.TenantID] = u
		}
		res.Solicitudes++
		u.Solicitudes++
		if facturable(e) {
			res.Timbrados++
			u.Timbrados++
		}
		if e.Estatus == stamping.EstatusError || e.Estatus == stamping.EstatusPendiente {
			res.Fallos++
			u.Fallos++
			resp := e.Responsable
			if resp == "" {
				resp = "sin_clasificar"
			}
			res.PorResponsable[resp]++
		}
		if e.Error != nil {
			k := e.Error.Codigo + "|" + e.Responsable
			ef := errs[k]
			if ef == nil {
				ef = &ErrorFrecuente{Codigo: e.Error.Codigo, Responsable: e.Responsable}
				errs[k] = ef
			}
			ef.Cantidad++
			if !e.SolicitadaAt.Before(ef.UltimoAt) {
				ef.UltimoAt, ef.Mensaje = e.SolicitadaAt, e.Error.Mensaje
			}
		}
		if e.LatenciaPACms > 0 {
			lat = append(lat, e.LatenciaPACms)
		}
	}
	slices.Sort(lat)
	if n := len(lat); n > 0 {
		res.LatenciaPAC = Latencia{P50: lat[(n-1)*50/100], P95: lat[(n-1)*95/100]}
	}
	for _, ef := range errs {
		res.Errores = append(res.Errores, *ef)
	}
	sort.Slice(res.Errores, func(i, j int) bool { return res.Errores[i].Cantidad > res.Errores[j].Cantidad })
	for _, u := range tenants {
		res.PorTenant = append(res.PorTenant, *u)
	}
	sort.Slice(res.PorTenant, func(i, j int) bool { return res.PorTenant[i].Solicitudes > res.PorTenant[j].Solicitudes })
	return res, nil
}

func (r *MemEventos) Serie(_ context.Context, f Filtro, desde, hasta time.Time, por Granularidad) ([]PuntoTendencia, error) {
	if r.Fail != nil {
		return nil, r.Fail
	}
	m := map[time.Time]*PuntoTendencia{}
	for _, e := range r.E {
		if e.Operacion != "" || !enRango(e.SolicitadaAt, desde, hasta) || !f.incluye(e) {
			continue
		}
		k := por.Trunca(e.SolicitadaAt)
		if m[k] == nil {
			m[k] = &PuntoTendencia{Inicio: k}
		}
		m[k].Solicitudes++
		if facturable(e) {
			m[k].Timbrados++
		}
		if e.Estatus == stamping.EstatusError || e.Estatus == stamping.EstatusPendiente {
			m[k].Fallos++
		}
		if l := e.LatenciaPACms; l > 0 && (m[k].LatenciaP95 == nil || l > *m[k].LatenciaP95) {
			m[k].LatenciaP95 = &l
		}
	}
	out := make([]PuntoTendencia, 0, len(m))
	for _, p := range m {
		out = append(out, *p)
	}
	return out, nil
}

func (r *MemEventos) Desglose(_ context.Context, f Filtro, desde, hasta time.Time) ([]ConteoDetalle, error) {
	if r.Fail != nil {
		return nil, r.Fail
	}
	m := map[[3]string]*ConteoDetalle{}
	for _, e := range r.E {
		if e.Operacion != "" || !enRango(e.SolicitadaAt, desde, hasta) || !f.incluye(e) {
			continue
		}
		k := [3]string{e.TenantID, e.RFCEmisor, e.Tipo}
		if m[k] == nil {
			m[k] = &ConteoDetalle{TenantID: k[0], Emisor: k[1], Tipo: k[2]}
		}
		m[k].Solicitudes++
		if facturable(e) {
			m[k].Timbrados++
		}
		if e.Estatus == stamping.EstatusError || e.Estatus == stamping.EstatusPendiente {
			m[k].Fallos++
		}
	}
	out := make([]ConteoDetalle, 0, len(m))
	for _, c := range m {
		out = append(out, *c)
	}
	return out, nil
}

func (r *MemEventos) Facturables(_ context.Context, desde, hasta time.Time) ([]ConteoFacturable, error) {
	if r.Fail != nil {
		return nil, r.Fail
	}
	m := map[[3]string]int64{}
	for _, e := range r.E {
		if facturable(e) && enRango(*e.TimbradaAt, desde, hasta) {
			m[[3]string{e.TenantID, e.RFCEmisor, e.Tipo}]++
		}
	}
	var out []ConteoFacturable
	for k, n := range m {
		out = append(out, ConteoFacturable{TenantID: k[0], Emisor: k[1], Tipo: k[2], Cantidad: n})
	}
	return out, nil
}

func (r *MemEventos) DetalleFacturable(_ context.Context, tenantID string, desde, hasta time.Time, fn func(stamping.Evento) error) error {
	if r.Fail != nil {
		return r.Fail
	}
	var out []stamping.Evento
	for _, e := range r.E {
		if e.TenantID == tenantID && facturable(e) && enRango(*e.TimbradaAt, desde, hasta) {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].TimbradaAt.Before(*out[j].TimbradaAt) })
	for _, e := range out {
		if err := fn(e); err != nil {
			return err
		}
	}
	return nil
}

// MemTarifas implementa TarifaRepo en memoria.
type MemTarifas struct {
	T    []Tarifa
	Fail error
}

func (r *MemTarifas) Guardar(_ context.Context, t Tarifa) error {
	if r.Fail != nil {
		return r.Fail
	}
	r.T = slices.DeleteFunc(r.T, func(x Tarifa) bool { return x.TenantID == t.TenantID && x.VigenteDesde == t.VigenteDesde })
	r.T = append(r.T, t)
	return nil
}

func (r *MemTarifas) Listar(_ context.Context, tenantID string) ([]Tarifa, error) {
	if r.Fail != nil {
		return nil, r.Fail
	}
	var out []Tarifa
	for _, t := range r.T {
		if t.TenantID == tenantID {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].VigenteDesde > out[j].VigenteDesde })
	return out, nil
}

func (r *MemTarifas) Todas(context.Context) ([]Tarifa, error) {
	if r.Fail != nil {
		return nil, r.Fail
	}
	return slices.Clone(r.T), nil
}

// MemCortes implementa CorteRepo en memoria.
type MemCortes struct {
	M    map[string]Corte
	Fail error
}

func (r *MemCortes) Crear(_ context.Context, c Corte) error {
	if r.Fail != nil {
		return r.Fail
	}
	if _, ok := r.M[c.Periodo]; ok {
		return ErrExists
	}
	r.M[c.Periodo] = c
	return nil
}

func (r *MemCortes) Obtener(_ context.Context, periodo string) (Corte, error) {
	if r.Fail != nil {
		return Corte{}, r.Fail
	}
	c, ok := r.M[periodo]
	if !ok {
		return Corte{}, ErrNotFound
	}
	return c, nil
}

// MemSaldos implementa SaldoRepo en memoria.
type MemSaldos struct {
	L    []LecturaSaldo
	Fail error
}

func (r *MemSaldos) Registrar(_ context.Context, l LecturaSaldo) error {
	if r.Fail != nil {
		return r.Fail
	}
	r.L = append(r.L, l)
	return nil
}

func (r *MemSaldos) Extremos(_ context.Context, desde, hasta time.Time) (*LecturaSaldo, *LecturaSaldo, error) {
	if r.Fail != nil {
		return nil, nil, r.Fail
	}
	var primera, ultima *LecturaSaldo
	for i := range r.L {
		l := &r.L[i]
		if !enRango(l.At, desde, hasta) {
			continue
		}
		if primera == nil || l.At.Before(primera.At) {
			primera = l
		}
		if ultima == nil || l.At.After(ultima.At) {
			ultima = l
		}
	}
	return primera, ultima, nil
}

// FakeSaldoMetricas guarda los saldos publicados.
type FakeSaldoMetricas struct{ V []int64 }

func (f *FakeSaldoMetricas) Saldo(d int64) { f.V = append(f.V, d) }
