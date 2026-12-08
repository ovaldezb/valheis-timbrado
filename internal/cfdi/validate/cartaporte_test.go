package validate

import (
	"context"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

func cpOf(c *cfdi.Comprobante) *cfdi.CartaPorte { return c.Complemento.CartaPorte }
func ubic(c *cfdi.Comprobante, i int) *cfdi.Ubicacion {
	return &cpOf(c).Ubicaciones.Ubicacion[i]
}
func merc(c *cfdi.Comprobante) *cfdi.Mercancia { return &cpOf(c).Mercancias.Mercancia[0] }
func auto(c *cfdi.Comprobante) *cfdi.Autotransporte {
	return cpOf(c).Mercancias.Autotransporte
}
func figura(c *cfdi.Comprobante) *cfdi.TiposFigura { return &cpOf(c).FiguraTransporte.TiposFigura[0] }

const pcp = "Complemento.CartaPorte"

func TestCartaPorte(t *testing.T) {
	correr(t, []caso{
		{"version", cpv, func(c *cfdi.Comprobante) { cpOf(c).Version = "3.0" }, pcp + ".@Version", "no permitido"},
		{"idccp", cpv, func(c *cfdi.Comprobante) { cpOf(c).IdCCP = "XYZ" }, pcp + ".@IdCCP", "formato"},
		{"istmo", cpv, func(c *cfdi.Comprobante) { cpOf(c).RegistroISTMO = "Sí" }, pcp + ".@RegistroISTMO", "Interoceánico"},
		{"transp internac", cpv, func(c *cfdi.Comprobante) { cpOf(c).TranspInternac = "Si" }, pcp + ".@TranspInternac", "no permitido"},
		{"nacional con via", cpv, func(c *cfdi.Comprobante) { cpOf(c).ViaEntradaSalida = "01" }, pcp + ".@ViaEntradaSalida", "internacional"},
		{"nacional con regimenes", cpv, func(c *cfdi.Comprobante) { cpOf(c).RegimenesAduaneros = &cfdi.RegimenesAduaneros{} }, pcp + ".RegimenesAduaneros", "internacional"},
		{"internacional sin datos", cpv, func(c *cfdi.Comprobante) { cpOf(c).TranspInternac = "Sí" }, pcp + ".@EntradaSalidaMerc", "obligatorio"},
		{"internacional entrada invalida", cpv, func(c *cfdi.Comprobante) {
			cpOf(c).TranspInternac, cpOf(c).EntradaSalidaMerc = "Sí", "Ambas"
		}, pcp + ".@EntradaSalidaMerc", "no permitido"},
		{"internacional sin regimen", cpv, func(c *cfdi.Comprobante) { cpOf(c).TranspInternac = "Sí" }, pcp + ".RegimenesAduaneros", "obligatorio"},
		{"internacional regimen", cpv, func(c *cfdi.Comprobante) {
			cpOf(c).TranspInternac = "Sí"
			cpOf(c).RegimenesAduaneros = &cfdi.RegimenesAduaneros{RegimenAduaneroCCP: []cfdi.RegimenAduaneroCCP{{RegimenAduanero: "ZZZ"}}}
		}, pcp + ".RegimenesAduaneros.RegimenAduaneroCCP[0].@RegimenAduanero", "no existe"},
		{"internacional fraccion", cpv, func(c *cfdi.Comprobante) { cpOf(c).TranspInternac = "Sí" }, pcp + ".Mercancias.Mercancia[0].@FraccionArancelaria", "obligatorio"},
		{"internacional fraccion formato", cpv, func(c *cfdi.Comprobante) {
			cpOf(c).TranspInternac = "Sí"
			merc(c).FraccionArancelaria = "123"
		}, pcp + ".Mercancias.Mercancia[0].@FraccionArancelaria", "8 dígitos"},
		{"entrada sin pedimento", cpv, func(c *cfdi.Comprobante) {
			cpOf(c).TranspInternac, cpOf(c).EntradaSalidaMerc = "Sí", "Entrada"
		}, pcp + ".Mercancias.Mercancia[0].DocumentacionAduanera", "obligatorio"},
		{"nacional con fraccion", cpv, func(c *cfdi.Comprobante) { merc(c).FraccionArancelaria = "12345678" }, pcp + ".Mercancias.Mercancia[0].@FraccionArancelaria", "internacional"},
		{"nacional con pedimento", cpv, func(c *cfdi.Comprobante) {
			merc(c).DocumentacionAduanera = []cfdi.DocumentacionAduanera{{TipoDocumento: "99"}}
		}, pcp + ".Mercancias.Mercancia[0].DocumentacionAduanera", "internacional"},
		{"documento aduanero", cpv, func(c *cfdi.Comprobante) {
			merc(c).DocumentacionAduanera = []cfdi.DocumentacionAduanera{{TipoDocumento: "99"}}
		}, pcp + ".Mercancias.Mercancia[0].DocumentacionAduanera[0].@TipoDocumento", "no existe"},

		{"sin ubicaciones", cpv, func(c *cfdi.Comprobante) { cpOf(c).Ubicaciones = nil }, pcp + ".Ubicaciones.Ubicacion", "origen y un destino"},
		{"sin destino", cpv, func(c *cfdi.Comprobante) {
			ubic(c, 1).TipoUbicacion, ubic(c, 1).IDUbicacion, ubic(c, 1).DistanciaRecorrida = "Origen", "OR000002", ""
		}, pcp + ".Ubicaciones.Ubicacion", "falta la ubicación de destino"},
		{"sin origen", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).TipoUbicacion, ubic(c, 0).IDUbicacion = "Destino", "DE000002" }, pcp + ".Ubicaciones.Ubicacion", "falta la ubicación de origen"},
		{"tipo ubicacion", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).TipoUbicacion = "Escala" }, pcp + ".Ubicaciones.Ubicacion[0].@TipoUbicacion", "no permitido"},
		{"id ubicacion", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).IDUbicacion = "DE000001" }, pcp + ".Ubicaciones.Ubicacion[0].@IDUbicacion", "formato"},
		{"origen con distancia", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).DistanciaRecorrida = "10" }, pcp + ".Ubicaciones.Ubicacion[0].@DistanciaRecorrida", "solo en destinos"},
		{"destino sin distancia", cpv, func(c *cfdi.Comprobante) { ubic(c, 1).DistanciaRecorrida = "" }, pcp + ".Ubicaciones.Ubicacion[1].@DistanciaRecorrida", "obligatorio"},
		{"total distancia", cpv, func(c *cfdi.Comprobante) { cpOf(c).TotalDistRec = "300" }, pcp + ".@TotalDistRec", "calculado"},
		{"llegada antes de salida", cpv, func(c *cfdi.Comprobante) { ubic(c, 1).FechaHoraSalidaLlegada = "2026-12-07T07:00:00" }, pcp + ".Ubicaciones.Ubicacion[1].@FechaHoraSalidaLlegada", "posterior"},
		{"rfc ubicacion", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).RFCRemitenteDestinatario = "X" }, pcp + ".Ubicaciones.Ubicacion[0].@RFCRemitenteDestinatario", "inválido"},
		{"extranjero ubicacion", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).RFCRemitenteDestinatario = "XEXX010101000" }, pcp + ".Ubicaciones.Ubicacion[0].@NumRegIdTrib", "obligatorio"},
		{"nacional con residencia", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).ResidenciaFiscal = "USA" }, pcp + ".Ubicaciones.Ubicacion[0].@ResidenciaFiscal", "extranjero"},
		{"sin domicilio", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).Domicilio = nil }, pcp + ".Ubicaciones.Ubicacion[0].Domicilio", "obligatorio"},
		{"estado", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).Domicilio.Estado = "XXX" }, pcp + ".Ubicaciones.Ubicacion[0].Domicilio.@Estado", "no existe"},
		{"estado falta", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).Domicilio.Estado = "" }, pcp + ".Ubicaciones.Ubicacion[0].Domicilio.@Estado", "obligatorio"},
		{"pais", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).Domicilio.Pais = "ZZZ" }, pcp + ".Ubicaciones.Ubicacion[0].Domicilio.@Pais", "no existe"},
		{"cp", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).Domicilio.CodigoPostal = "99999" }, pcp + ".Ubicaciones.Ubicacion[0].Domicilio.@CodigoPostal", "no existe"},
		{"municipio", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).Domicilio.Municipio = "999" }, pcp + ".Ubicaciones.Ubicacion[0].Domicilio.@Municipio", "no existe"},
		{"localidad", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).Domicilio.Localidad = "99" }, pcp + ".Ubicaciones.Ubicacion[0].Domicilio.@Localidad", "no existe"},
		{"colonia", cpv, func(c *cfdi.Comprobante) { ubic(c, 0).Domicilio.Colonia = "9999" }, pcp + ".Ubicaciones.Ubicacion[0].Domicilio.@Colonia", "no existe"},
		{"estado usa", cpv, func(c *cfdi.Comprobante) {
			d := ubic(c, 0).Domicilio
			d.Pais, d.Estado, d.CodigoPostal = "USA", "ZZ", "78041"
		}, pcp + ".Ubicaciones.Ubicacion[0].Domicilio.@Estado", "no existe"},

		{"sin mercancias", cpv, func(c *cfdi.Comprobante) { cpOf(c).Mercancias = nil }, pcp + ".Mercancias", "obligatorio"},
		{"num mercancias", cpv, func(c *cfdi.Comprobante) { cpOf(c).Mercancias.NumTotalMercancias = "2" }, pcp + ".Mercancias.@NumTotalMercancias", "número de nodos"},
		{"sin mercancia", cpv, func(c *cfdi.Comprobante) { cpOf(c).Mercancias.Mercancia = nil }, pcp + ".Mercancias.Mercancia", "al menos"},
		{"peso total", cpv, func(c *cfdi.Comprobante) { cpOf(c).Mercancias.PesoBrutoTotal = "999.000" }, pcp + ".Mercancias.@PesoBrutoTotal", "calculado"},
		{"peso neto", cpv, func(c *cfdi.Comprobante) { cpOf(c).Mercancias.PesoNetoTotal = "-1" }, pcp + ".Mercancias.@PesoNetoTotal", "no negativo"},
		{"unidad peso", cpv, func(c *cfdi.Comprobante) { cpOf(c).Mercancias.UnidadPeso = "LBR" }, pcp + ".Mercancias.@UnidadPeso", "no existe"},
		{"bienes", cpv, func(c *cfdi.Comprobante) { merc(c).BienesTransp = "99999999" }, pcp + ".Mercancias.Mercancia[0].@BienesTransp", "no existe"},
		{"peso kg", cpv, func(c *cfdi.Comprobante) { merc(c).PesoEnKg = "0" }, pcp + ".Mercancias.Mercancia[0].@PesoEnKg", "mayor que cero"},
		{"moneda mercancia", cpv, func(c *cfdi.Comprobante) { merc(c).Moneda = "ZZZ" }, pcp + ".Mercancias.Mercancia[0].@Moneda", "no existe"},
		{"valor mercancia", cpv, func(c *cfdi.Comprobante) { merc(c).ValorMercancia = "x" }, pcp + ".Mercancias.Mercancia[0].@ValorMercancia", "decimal"},
		{"material valor", cpv, func(c *cfdi.Comprobante) { merc(c).MaterialPeligroso = "Si" }, pcp + ".Mercancias.Mercancia[0].@MaterialPeligroso", "no permitido"},
		{"material obligatorio", cpv, func(c *cfdi.Comprobante) { merc(c).BienesTransp = "12352104" }, pcp + ".Mercancias.Mercancia[0].@MaterialPeligroso", "es material peligroso"},
		{"material no aplica", cpv, func(c *cfdi.Comprobante) { merc(c).BienesTransp = "50202201" }, pcp + ".Mercancias.Mercancia[0].@MaterialPeligroso", "no es material peligroso"},
		{"peligroso sin clave", cpv, func(c *cfdi.Comprobante) { merc(c).MaterialPeligroso = "Sí" }, pcp + ".Mercancias.Mercancia[0].@CveMaterialPeligroso", "obligatorio"},
		{"peligroso sin seguro ambiental", cpv, func(c *cfdi.Comprobante) {
			merc(c).MaterialPeligroso, merc(c).CveMaterialPeligroso, merc(c).Embalaje = "Sí", "1203", "4H2"
		}, pcp + ".Mercancias.Autotransporte.Seguros.@AseguraMedAmbiente", "obligatorio"},
		{"no peligroso con clave", cpv, func(c *cfdi.Comprobante) { merc(c).Embalaje = "4H2" }, pcp + ".Mercancias.Mercancia[0].@Embalaje", "material peligroso"},

		{"sin autotransporte", cpv, func(c *cfdi.Comprobante) { cpOf(c).Mercancias.Autotransporte = nil }, pcp + ".Mercancias.Autotransporte", "solo soporta autotransporte"},
		{"permiso", cpv, func(c *cfdi.Comprobante) { auto(c).PermSCT = "X" }, pcp + ".Mercancias.Autotransporte.@PermSCT", "no existe"},
		{"sin vehiculo", cpv, func(c *cfdi.Comprobante) { auto(c).IdentificacionVehicular = nil }, pcp + ".Mercancias.Autotransporte.IdentificacionVehicular", "obligatorio"},
		{"placa", cpv, func(c *cfdi.Comprobante) { auto(c).IdentificacionVehicular.PlacaVM = "AB-12" }, pcp + ".Mercancias.Autotransporte.IdentificacionVehicular.@PlacaVM", "guiones"},
		{"anio", cpv, func(c *cfdi.Comprobante) { auto(c).IdentificacionVehicular.AnioModeloVM = "20" }, pcp + ".Mercancias.Autotransporte.IdentificacionVehicular.@AnioModeloVM", "4 dígitos"},
		{"config", cpv, func(c *cfdi.Comprobante) { auto(c).IdentificacionVehicular.ConfigVehicular = "ZZ" }, pcp + ".Mercancias.Autotransporte.IdentificacionVehicular.@ConfigVehicular", "no existe"},
		{"sin seguros", cpv, func(c *cfdi.Comprobante) { auto(c).Seguros = nil }, pcp + ".Mercancias.Autotransporte.Seguros", "obligatorio"},
		{"sin poliza", cpv, func(c *cfdi.Comprobante) { auto(c).Seguros.PolizaRespCivil = "" }, pcp + ".Mercancias.Autotransporte.Seguros.@PolizaRespCivil", "obligatorio"},
		{"remolque obligatorio", cpv, func(c *cfdi.Comprobante) { auto(c).Remolques = nil }, pcp + ".Mercancias.Autotransporte.Remolques", "obligatorio"},
		{"remolque no aplica", cpv, func(c *cfdi.Comprobante) { auto(c).IdentificacionVehicular.ConfigVehicular = "C2" }, pcp + ".Mercancias.Autotransporte.Remolques", "no lleva remolque"},
		{"remolques tres", cpv, func(c *cfdi.Comprobante) {
			r := auto(c).Remolques.Remolque[0]
			auto(c).Remolques.Remolque = []cfdi.Remolque{r, r, r}
		}, pcp + ".Mercancias.Autotransporte.Remolques.Remolque", "uno o dos"},
		{"subtipo", cpv, func(c *cfdi.Comprobante) { auto(c).Remolques.Remolque[0].SubTipoRem = "X" }, pcp + ".Mercancias.Autotransporte.Remolques.Remolque[0].@SubTipoRem", "no existe"},
		{"placa remolque", cpv, func(c *cfdi.Comprobante) { auto(c).Remolques.Remolque[0].Placa = "x" }, pcp + ".Mercancias.Autotransporte.Remolques.Remolque[0].@Placa", "guiones"},

		{"sin figuras", cpv, func(c *cfdi.Comprobante) { cpOf(c).FiguraTransporte = nil }, pcp + ".FiguraTransporte.TiposFigura", "operador"},
		{"tipo figura", cpv, func(c *cfdi.Comprobante) { figura(c).TipoFigura = "09" }, pcp + ".FiguraTransporte.TiposFigura[0].@TipoFigura", "no existe"},
		{"operador sin licencia", cpv, func(c *cfdi.Comprobante) { figura(c).NumLicencia = "" }, pcp + ".FiguraTransporte.TiposFigura[0].@NumLicencia", "obligatorio"},
		{"licencia corta", cpv, func(c *cfdi.Comprobante) { figura(c).NumLicencia = "123" }, pcp + ".FiguraTransporte.TiposFigura[0].@NumLicencia", "6 a 16"},
		{"operador sin rfc", cpv, func(c *cfdi.Comprobante) { figura(c).RFCFigura = "" }, pcp + ".FiguraTransporte.TiposFigura[0].@RFCFigura", "obligatorio"},
		{"operador con partes", cpv, func(c *cfdi.Comprobante) {
			figura(c).PartesTransporte = []cfdi.PartesTransporte{{ParteTransporte: "PT01"}}
		}, pcp + ".FiguraTransporte.TiposFigura[0].PartesTransporte", "no aplica"},
		{"propietario sin partes", cpv, func(c *cfdi.Comprobante) { figura(c).TipoFigura = "02" }, pcp + ".FiguraTransporte.TiposFigura[0].PartesTransporte", "obligatorio"},
		{"parte", cpv, func(c *cfdi.Comprobante) {
			figura(c).TipoFigura = "02"
			figura(c).PartesTransporte = []cfdi.PartesTransporte{{ParteTransporte: "PT99"}}
		}, pcp + ".FiguraTransporte.TiposFigura[0].PartesTransporte[0].@ParteTransporte", "no existe"},
		{"figura extranjera con rfc", cpv, func(c *cfdi.Comprobante) { figura(c).ResidenciaFiscalFigura = "USA" }, pcp + ".FiguraTransporte.TiposFigura[0].@RFCFigura", "extranjera"},
		{"figura nacional con numreg", cpv, func(c *cfdi.Comprobante) { figura(c).NumRegIdTribFigura = "123" }, pcp + ".FiguraTransporte.TiposFigura[0].@NumRegIdTribFigura", "extranjera"},
		{"domicilio figura", cpv, func(c *cfdi.Comprobante) {
			figura(c).Domicilio = &cfdi.Domicilio{Estado: "NLE", Pais: "MEX", CodigoPostal: "99999"}
		}, pcp + ".FiguraTransporte.TiposFigura[0].Domicilio.@CodigoPostal", "no existe"},
	})
}

func TestCartaPorteVariantesValidas(t *testing.T) {
	casos := map[string]func(c *cfdi.Comprobante){
		"idccp del cliente": func(c *cfdi.Comprobante) { cpOf(c).IdCCP = "CCC12345-1234-1234-1234-123456789abc" },
		"internacional salida": func(c *cfdi.Comprobante) {
			cp := cpOf(c)
			cp.TranspInternac, cp.EntradaSalidaMerc, cp.PaisOrigenDestino, cp.ViaEntradaSalida = "Sí", "Salida", "USA", "01"
			cp.RegimenesAduaneros = &cfdi.RegimenesAduaneros{RegimenAduaneroCCP: []cfdi.RegimenAduaneroCCP{{RegimenAduanero: "EXD"}}}
			merc(c).FraccionArancelaria = "12345678"
			d := ubic(c, 1).Domicilio
			d.Pais, d.Estado, d.CodigoPostal = "USA", "TX", "78041"
		},
		"material peligroso": func(c *cfdi.Comprobante) {
			merc(c).MaterialPeligroso, merc(c).CveMaterialPeligroso, merc(c).Embalaje = "Sí", "1203", "4H2"
			s := auto(c).Seguros
			s.AseguraMedAmbiente, s.PolizaMedAmbiente = "ASEGURADORA DE PRUEBA", "999"
		},
		"figura extranjera y propietario": func(c *cfdi.Comprobante) {
			f := figura(c)
			cpOf(c).FiguraTransporte.TiposFigura = append(cpOf(c).FiguraTransporte.TiposFigura, cfdi.TiposFigura{
				TipoFigura: "02", NombreFigura: "PROPIETARIO", ResidenciaFiscalFigura: "USA", NumRegIdTribFigura: "123456789",
				PartesTransporte: []cfdi.PartesTransporte{{ParteTransporte: "PT01"}},
			})
			f.Domicilio = &cfdi.Domicilio{Estado: "NLE", Pais: "MEX", CodigoPostal: "64000", Municipio: "039", Localidad: "07", Colonia: "0001"}
		},
		"domicilio otro pais": func(c *cfdi.Comprobante) {
			figura(c).Domicilio = &cfdi.Domicilio{Estado: "Ontario", Pais: "MEX", CodigoPostal: "64000"}
			figura(c).Domicilio.Pais = "USA"
			figura(c).Domicilio.Estado = "TX"
		},
		"vehiculo sin remolque opcional": func(c *cfdi.Comprobante) {
			auto(c).IdentificacionVehicular.ConfigVehicular = "VL"
			auto(c).Remolques = nil
		},
	}
	for n, mutar := range casos {
		t.Run(n, func(t *testing.T) {
			c := vector(t, cpv)
			mutar(c)
			if err := validador().Validate(context.Background(), emisor.IngresoCartaPorte, c); err != nil {
				t.Fatalf("%+v", apperr.As(err).Fields)
			}
		})
	}
}
