package validate

import (
	"regexp"
	"strconv"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
)

var (
	reIdCCP       = regexp.MustCompile(`^CCC[a-fA-F0-9]{5}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
	reIDOrigen    = regexp.MustCompile(`^OR[0-9]{6}$`)
	reIDDestino   = regexp.MustCompile(`^DE[0-9]{6}$`)
	rePlaca       = regexp.MustCompile(`^[A-Z0-9]{5,7}$`)
	reAnioModelo  = regexp.MustCompile(`^(19|20)[0-9]{2}$`)
	reLicencia    = regexp.MustCompile(`^.{6,16}$`)
	reFraccionAra = regexp.MustCompile(`^[0-9]{8}$`)
)

// Valores de los atributos "material_peligroso" (c_ClaveProdServCP) y "remolque"
// (c_ConfigAutotransporte): "0" no aplica, "1" obligatorio, "0,1" opcional.
const (
	attrNoAplica    = "0"
	attrObligatorio = "1"
)

func (r *run) cartaPorte(c *cfdi.Comprobante) {
	if c.Complemento == nil || c.Complemento.CartaPorte == nil {
		return
	}
	cp := c.Complemento.CartaPorte
	const p = "Complemento.CartaPorte"
	r.igual(p+".@Version", cp.Version, "3.1")
	if cp.IdCCP != "" && !reIdCCP.MatchString(cp.IdCCP) {
		r.add(p+".@IdCCP", "formato inválido (o se omite y lo genera el servicio)", "CCCxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx")
	}
	r.ausente(p+".@RegistroISTMO", cp.RegistroISTMO, "el servicio no soporta el Corredor Interoceánico")
	r.ausente(p+".@UbicacionPoloOrigen", cp.UbicacionPoloOrigen, "el servicio no soporta el Corredor Interoceánico")
	r.ausente(p+".@UbicacionPoloDestino", cp.UbicacionPoloDestino, "el servicio no soporta el Corredor Interoceánico")

	internacional := false
	switch cp.TranspInternac {
	case "Sí":
		internacional = true
		if r.req(p+".@EntradaSalidaMerc", cp.EntradaSalidaMerc) && cp.EntradaSalidaMerc != "Entrada" && cp.EntradaSalidaMerc != "Salida" {
			r.add(p+".@EntradaSalidaMerc", "valor no permitido", "Entrada | Salida")
		}
		r.claveReq(p+".@PaisOrigenDestino", catalog.Pais, cp.PaisOrigenDestino)
		r.claveReq(p+".@ViaEntradaSalida", catalog.CveTransporte, cp.ViaEntradaSalida)
		if cp.RegimenesAduaneros == nil || len(cp.RegimenesAduaneros.RegimenAduaneroCCP) == 0 {
			r.add(p+".RegimenesAduaneros", "obligatorio en transporte internacional", "")
		} else {
			for i, x := range cp.RegimenesAduaneros.RegimenAduaneroCCP {
				r.claveReq(at(p+".RegimenesAduaneros.RegimenAduaneroCCP", i)+".@RegimenAduanero", catalog.RegimenAduanero, x.RegimenAduanero)
			}
		}
	case "No":
		r.ausente(p+".@EntradaSalidaMerc", cp.EntradaSalidaMerc, "solo en transporte internacional")
		r.ausente(p+".@PaisOrigenDestino", cp.PaisOrigenDestino, "solo en transporte internacional")
		r.ausente(p+".@ViaEntradaSalida", cp.ViaEntradaSalida, "solo en transporte internacional")
		if cp.RegimenesAduaneros != nil {
			r.add(p+".RegimenesAduaneros", "solo en transporte internacional", "")
		}
	default:
		r.add(p+".@TranspInternac", "valor no permitido", "Sí | No")
	}

	r.ubicaciones(p, cp)
	r.mercancias(p+".Mercancias", cp.Mercancias, internacional, cp.EntradaSalidaMerc == "Entrada")
	r.figuras(p+".FiguraTransporte", cp.FiguraTransporte)
}

func (r *run) ubicaciones(p string, cp *cfdi.CartaPorte) {
	if cp.Ubicaciones == nil || len(cp.Ubicaciones.Ubicacion) < 2 {
		r.add(p+".Ubicaciones.Ubicacion", "debe haber al menos un origen y un destino", "")
		return
	}
	var origenes, destinos int
	var primeraSalida time.Time
	distancia, distOK := cero, true
	for i, u := range cp.Ubicaciones.Ubicacion {
		q := at(p+".Ubicaciones.Ubicacion", i)
		re := reIDOrigen
		switch u.TipoUbicacion {
		case "Origen":
			origenes++
			r.ausente(q+".@DistanciaRecorrida", u.DistanciaRecorrida, "solo en destinos")
		case "Destino":
			destinos++
			re = reIDDestino
			r.req(q+".@DistanciaRecorrida", u.DistanciaRecorrida)
			if d, ok := r.positivo(q+".@DistanciaRecorrida", u.DistanciaRecorrida); ok && r.maxDec(q+".@DistanciaRecorrida", d, 2) {
				distancia = distancia.Add(d)
			} else {
				distOK = false
			}
		default:
			r.add(q+".@TipoUbicacion", "valor no permitido", "Origen | Destino")
			continue
		}
		if u.IDUbicacion != "" && !re.MatchString(u.IDUbicacion) {
			r.add(q+".@IDUbicacion", "formato inválido", re.String())
		}
		r.rfcUbicacion(q, u)
		if t, ok := r.fecha(q+".@FechaHoraSalidaLlegada", u.FechaHoraSalidaLlegada); ok {
			switch {
			case u.TipoUbicacion == "Origen" && (primeraSalida.IsZero() || t.Before(primeraSalida)):
				primeraSalida = t
			case u.TipoUbicacion == "Destino" && !primeraSalida.IsZero() && !t.After(primeraSalida):
				r.add(q+".@FechaHoraSalidaLlegada", "la llegada debe ser posterior a la salida del origen", "")
			}
		}
		if u.Domicilio == nil {
			r.add(q+".Domicilio", "obligatorio en autotransporte", "")
		} else {
			r.domicilio(q+".Domicilio", u.Domicilio)
		}
	}
	if origenes == 0 {
		r.add(p+".Ubicaciones.Ubicacion", "falta la ubicación de origen", "")
	}
	if destinos == 0 {
		r.add(p+".Ubicaciones.Ubicacion", "falta la ubicación de destino", "")
	}
	if r.req(p+".@TotalDistRec", cp.TotalDistRec) {
		if t, ok := r.positivo(p+".@TotalDistRec", cp.TotalDistRec); ok && distOK && destinos > 0 {
			r.mismo(p+".@TotalDistRec", t, distancia)
		}
	}
}

func (r *run) rfcUbicacion(q string, u cfdi.Ubicacion) {
	if u.RFCRemitenteDestinatario == "XEXX010101000" {
		r.req(q+".@NumRegIdTrib", u.NumRegIdTrib)
		r.claveReq(q+".@ResidenciaFiscal", catalog.Pais, u.ResidenciaFiscal)
	} else {
		r.ausente(q+".@NumRegIdTrib", u.NumRegIdTrib, "solo con RFC de extranjero")
		r.ausente(q+".@ResidenciaFiscal", u.ResidenciaFiscal, "solo con RFC de extranjero")
	}
	r.rfc(q+".@RFCRemitenteDestinatario", u.RFCRemitenteDestinatario)
}

func (r *run) domicilio(q string, d *cfdi.Domicilio) {
	if _, ok := r.claveReq(q+".@Pais", catalog.Pais, d.Pais); !ok {
		return
	}
	if !r.req(q+".@Estado", d.Estado) {
		return
	}
	r.req(q+".@CodigoPostal", d.CodigoPostal)
	// c_Estado, c_Municipio, c_Localidad y c_Colonia solo cubren México, Estados Unidos y Canadá; las
	// claves de los demás países son texto libre.
	switch d.Pais {
	case "MEX":
		r.clave(q+".@Estado", catalog.Estado, d.Pais+":"+d.Estado)
		r.clave(q+".@CodigoPostal", catalog.CodigoPostal, d.CodigoPostal)
		if d.Municipio != "" {
			r.clave(q+".@Municipio", catalog.Municipio, d.Estado+":"+d.Municipio)
		}
		if d.Localidad != "" {
			r.clave(q+".@Localidad", catalog.Localidad, d.Estado+":"+d.Localidad)
		}
		if d.Colonia != "" {
			r.clave(q+".@Colonia", catalog.Colonia, d.CodigoPostal+":"+d.Colonia)
		}
	case "USA", "CAN":
		r.clave(q+".@Estado", catalog.Estado, d.Pais+":"+d.Estado)
	}
}

func (r *run) mercancias(p string, m *cfdi.Mercancias, internacional, entrada bool) {
	if m == nil {
		r.add(p, "obligatorio", "")
		return
	}
	r.claveReq(p+".@UnidadPeso", catalog.ClaveUnidadPeso, m.UnidadPeso)
	r.req(p+".@PesoBrutoTotal", m.PesoBrutoTotal)
	r.req(p+".@NumTotalMercancias", m.NumTotalMercancias)
	if len(m.Mercancia) == 0 {
		r.add(p+".Mercancia", "debe haber al menos una mercancía", "")
	}
	if n, err := strconv.Atoi(m.NumTotalMercancias); m.NumTotalMercancias != "" && (err != nil || n != len(m.Mercancia)) {
		r.add(p+".@NumTotalMercancias", "debe ser el número de nodos Mercancia", strconv.Itoa(len(m.Mercancia)))
	}

	peso, pesoOK, peligrosa := cero, true, false
	for i := range m.Mercancia {
		q := at(p+".Mercancia", i)
		w, ok, pel := r.mercancia(q, &m.Mercancia[i], internacional, entrada)
		if ok {
			peso = peso.Add(w)
		} else {
			pesoOK = false
		}
		peligrosa = peligrosa || pel
	}
	if t, ok := r.positivo(p+".@PesoBrutoTotal", m.PesoBrutoTotal); ok && r.maxDec(p+".@PesoBrutoTotal", t, 3) && pesoOK && len(m.Mercancia) > 0 {
		r.mismo(p+".@PesoBrutoTotal", t, peso)
	}
	if m.PesoNetoTotal != "" {
		r.positivo(p+".@PesoNetoTotal", m.PesoNetoTotal)
	}
	if m.Autotransporte == nil {
		r.add(p+".Autotransporte", "obligatorio: el servicio solo soporta autotransporte", "")
		return
	}
	r.autotransporte(p+".Autotransporte", m.Autotransporte, peligrosa)
}

// mercancia devuelve el peso en kg y si es material peligroso.
func (r *run) mercancia(q string, x *cfdi.Mercancia, internacional, entrada bool) (money.Decimal, bool, bool) {
	prod, okProd := r.claveReq(q+".@BienesTransp", catalog.ClaveProdServCP, x.BienesTransp)
	r.req(q+".@Descripcion", x.Descripcion)
	r.claveReq(q+".@ClaveUnidad", catalog.ClaveUnidad, x.ClaveUnidad)
	r.req(q+".@Cantidad", x.Cantidad)
	r.positivo(q+".@Cantidad", x.Cantidad)
	if x.Moneda != "" {
		r.clave(q+".@Moneda", catalog.Moneda, x.Moneda)
	}
	if x.ValorMercancia != "" {
		r.dec(q+".@ValorMercancia", x.ValorMercancia)
	}

	if internacional {
		if r.req(q+".@FraccionArancelaria", x.FraccionArancelaria) && !reFraccionAra.MatchString(x.FraccionArancelaria) {
			r.add(q+".@FraccionArancelaria", "debe tener 8 dígitos", "")
		}
		if entrada && len(x.DocumentacionAduanera) == 0 {
			r.add(q+".DocumentacionAduanera", "obligatorio en la entrada de mercancías al país", "")
		}
	} else {
		r.ausente(q+".@FraccionArancelaria", x.FraccionArancelaria, "solo en transporte internacional")
		r.ausente(q+".@UUIDComercioExt", x.UUIDComercioExt, "solo en transporte internacional")
		if len(x.DocumentacionAduanera) > 0 {
			r.add(q+".DocumentacionAduanera", "solo en transporte internacional", "")
		}
	}
	for i, d := range x.DocumentacionAduanera {
		r.claveReq(at(q+".DocumentacionAduanera", i)+".@TipoDocumento", catalog.DocumentoAduanero, d.TipoDocumento)
	}

	r.guias(q, x.GuiasIdentificacion)

	// Material peligroso según c_ClaveProdServCP.
	peligrosa := x.MaterialPeligroso == "Sí"
	if x.MaterialPeligroso != "" && x.MaterialPeligroso != "Sí" && x.MaterialPeligroso != "No" {
		r.add(q+".@MaterialPeligroso", "valor no permitido", "Sí | No")
	}
	if okProd {
		switch prod.Attrs["material_peligroso"] {
		case attrNoAplica:
			r.ausente(q+".@MaterialPeligroso", x.MaterialPeligroso, "la clave de BienesTransp no es material peligroso")
		case attrObligatorio:
			if x.MaterialPeligroso != "Sí" {
				r.add(q+".@MaterialPeligroso", "la clave de BienesTransp es material peligroso", "Sí")
			}
		default:
			r.req(q+".@MaterialPeligroso", x.MaterialPeligroso)
		}
	}
	if peligrosa {
		r.claveReq(q+".@CveMaterialPeligroso", catalog.MaterialPeligroso, x.CveMaterialPeligroso)
		r.claveReq(q+".@Embalaje", catalog.TipoEmbalaje, x.Embalaje)
	} else {
		r.ausente(q+".@CveMaterialPeligroso", x.CveMaterialPeligroso, "solo para material peligroso")
		r.ausente(q+".@Embalaje", x.Embalaje, "solo para material peligroso")
	}

	r.req(q+".@PesoEnKg", x.PesoEnKg)
	w, ok := r.positivo(q+".@PesoEnKg", x.PesoEnKg)
	ok = ok && r.maxDec(q+".@PesoEnKg", w, 3)
	return w, ok, peligrosa
}

func (r *run) autotransporte(p string, a *cfdi.Autotransporte, peligrosa bool) {
	r.claveReq(p+".@PermSCT", catalog.TipoPermiso, a.PermSCT)
	r.req(p+".@NumPermisoSCT", a.NumPermisoSCT)

	remolque := ""
	if v := a.IdentificacionVehicular; v == nil {
		r.add(p+".IdentificacionVehicular", "obligatorio", "")
	} else {
		q := p + ".IdentificacionVehicular"
		if cfg, ok := r.claveReq(q+".@ConfigVehicular", catalog.ConfigAutotransp, v.ConfigVehicular); ok {
			remolque = cfg.Attrs["remolque"]
		}
		r.req(q+".@PesoBrutoVehicular", v.PesoBrutoVehicular)
		r.positivo(q+".@PesoBrutoVehicular", v.PesoBrutoVehicular)
		if r.req(q+".@PlacaVM", v.PlacaVM) && !rePlaca.MatchString(v.PlacaVM) {
			r.add(q+".@PlacaVM", "debe tener de 5 a 7 letras mayúsculas o dígitos, sin guiones ni espacios", "")
		}
		if r.req(q+".@AnioModeloVM", v.AnioModeloVM) && !reAnioModelo.MatchString(v.AnioModeloVM) {
			r.add(q+".@AnioModeloVM", "año de 4 dígitos inválido", "")
		}
	}

	if s := a.Seguros; s == nil {
		r.add(p+".Seguros", "obligatorio", "")
	} else {
		q := p + ".Seguros"
		r.req(q+".@AseguraRespCivil", s.AseguraRespCivil)
		r.req(q+".@PolizaRespCivil", s.PolizaRespCivil)
		if peligrosa {
			r.req(q+".@AseguraMedAmbiente", s.AseguraMedAmbiente)
			r.req(q+".@PolizaMedAmbiente", s.PolizaMedAmbiente)
		}
	}

	var rems []cfdi.Remolque
	if a.Remolques != nil {
		rems = a.Remolques.Remolque
		if len(rems) == 0 || len(rems) > 2 {
			r.add(p+".Remolques.Remolque", "debe haber uno o dos remolques", "")
		}
	}
	switch {
	case remolque == attrObligatorio && len(rems) == 0:
		r.add(p+".Remolques", "obligatorio para la configuración vehicular", "")
	case remolque == attrNoAplica && a.Remolques != nil:
		r.add(p+".Remolques", "la configuración vehicular no lleva remolque", "")
	}
	for i, x := range rems {
		q := at(p+".Remolques.Remolque", i)
		r.claveReq(q+".@SubTipoRem", catalog.SubTipoRem, x.SubTipoRem)
		if r.req(q+".@Placa", x.Placa) && !rePlaca.MatchString(x.Placa) {
			r.add(q+".@Placa", "debe tener de 5 a 7 letras mayúsculas o dígitos, sin guiones ni espacios", "")
		}
	}
}

func (r *run) figuras(p string, f *cfdi.FiguraTransporte) {
	if f == nil || len(f.TiposFigura) == 0 {
		r.add(p+".TiposFigura", "obligatorio en autotransporte: al menos el operador", "")
		return
	}
	for i, x := range f.TiposFigura {
		q := at(p+".TiposFigura", i)
		r.claveReq(q+".@TipoFigura", catalog.FiguraTransporte, x.TipoFigura)
		r.req(q+".@NombreFigura", x.NombreFigura)
		extranjero := x.ResidenciaFiscalFigura != ""
		if extranjero {
			r.clave(q+".@ResidenciaFiscalFigura", catalog.Pais, x.ResidenciaFiscalFigura)
			r.req(q+".@NumRegIdTribFigura", x.NumRegIdTribFigura)
			r.ausente(q+".@RFCFigura", x.RFCFigura, "figura con residencia fiscal extranjera")
		} else {
			r.ausente(q+".@NumRegIdTribFigura", x.NumRegIdTribFigura, "solo con residencia fiscal extranjera")
		}
		if x.TipoFigura == "01" { // Operador
			if !extranjero {
				r.rfc(q+".@RFCFigura", x.RFCFigura)
			}
			if r.req(q+".@NumLicencia", x.NumLicencia) && !reLicencia.MatchString(x.NumLicencia) {
				r.add(q+".@NumLicencia", "debe tener de 6 a 16 caracteres", "")
			}
			if len(x.PartesTransporte) > 0 {
				r.add(q+".PartesTransporte", "no aplica al operador", "")
			}
		} else {
			if x.RFCFigura != "" {
				r.rfc(q+".@RFCFigura", x.RFCFigura)
			}
			if len(x.PartesTransporte) == 0 {
				r.add(q+".PartesTransporte", "obligatorio para propietario o arrendatario", "")
			}
		}
		for j, pt := range x.PartesTransporte {
			r.claveReq(at(q+".PartesTransporte", j)+".@ParteTransporte", catalog.ParteTransporte, pt.ParteTransporte)
		}
		if x.Domicilio != nil {
			r.domicilio(q+".Domicilio", x.Domicilio)
		}
	}
}
