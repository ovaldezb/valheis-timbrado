package catalog

import "context"

// Memory es un Reader en memoria para pruebas de otros paquetes y para desarrollo local.
type Memory struct {
	Entries map[string][]Entry // por catálogo
	Err     error
}

// Add agrega renglones y marca el catálogo como cargado.
func (m *Memory) Add(catalogo string, entries ...Entry) *Memory {
	if m.Entries == nil {
		m.Entries = map[string][]Entry{}
	}
	for i := range entries {
		entries[i].Catalogo = catalogo
	}
	m.Entries[catalogo] = append(m.Entries[catalogo], entries...)
	return m
}

// Loaded implementa Reader.
func (m *Memory) Loaded(_ context.Context, catalogo string) (bool, error) {
	if m.Err != nil {
		return false, m.Err
	}
	_, ok := m.Entries[catalogo]
	return ok, nil
}

// Get implementa Reader.
func (m *Memory) Get(_ context.Context, catalogo, clave string) (Entry, bool, error) {
	if m.Err != nil {
		return Entry{}, false, m.Err
	}
	for _, e := range m.Entries[catalogo] {
		if e.Clave == clave {
			return e, true, nil
		}
	}
	return Entry{}, false, nil
}

// List implementa Reader.
func (m *Memory) List(_ context.Context, catalogo string) ([]Entry, error) {
	if m.Err != nil {
		return nil, m.Err
	}
	return m.Entries[catalogo], nil
}

// Basic devuelve un catálogo mínimo con claves reales del SAT para pruebas.
func Basic() *Memory {
	m := &Memory{}
	m.Add(RegimenFiscal,
		Entry{Clave: "601", Descripcion: "General de Ley Personas Morales", Attrs: map[string]string{"fisica": "No", "moral": "Sí"}},
		Entry{Clave: "612", Descripcion: "Personas Físicas con Actividades Empresariales y Profesionales", Attrs: map[string]string{"fisica": "Sí", "moral": "No"}},
		Entry{Clave: "626", Descripcion: "Régimen Simplificado de Confianza", Attrs: map[string]string{"fisica": "Sí", "moral": "Sí"}},
	)
	m.Add(CodigoPostal, Entry{Clave: "42501"}, Entry{Clave: "50130"}, Entry{Clave: "01000"})
	m.Add(ClaveProdServ, Entry{Clave: "78101800"}, Entry{Clave: "84111506"}, Entry{Clave: "01010101"}, Entry{Clave: "80131500"})
	m.Add(ClaveUnidad, Entry{Clave: "E48"}, Entry{Clave: "ACT"}, Entry{Clave: "H87"})
	m.Add(ObjetoImp, Entry{Clave: "01"}, Entry{Clave: "02"}, Entry{Clave: "03"}, Entry{Clave: "04"})
	m.Add(Impuesto, Entry{Clave: "001"}, Entry{Clave: "002"}, Entry{Clave: "003"})
	m.Add(TipoFactor, Entry{Clave: "Tasa"}, Entry{Clave: "Cuota"}, Entry{Clave: "Exento"})
	fijo := func(imp, v string, tras, ret string) Entry {
		return Entry{Attrs: map[string]string{"rango_o_fijo": "Fijo", "valor_maximo": v, "impuesto": imp,
			"factor": "Tasa", "traslado": tras, "retencion": ret}}
	}
	m.Add(TasaOCuota,
		fijo("IVA", "0.000000", "Sí", "No"),
		fijo("IVA", "0.160000", "Sí", "No"),
		fijo("IVA", "0.080000", "Sí", "No"),
		Entry{Attrs: map[string]string{"rango_o_fijo": "Rango", "valor_minimo": "0.000000", "valor_maximo": "0.160000",
			"impuesto": "IVA", "factor": "Tasa", "traslado": "No", "retencion": "Sí"}},
		Entry{Attrs: map[string]string{"rango_o_fijo": "Rango", "valor_minimo": "0.000000", "valor_maximo": "0.350000",
			"impuesto": "ISR", "factor": "Tasa", "traslado": "No", "retencion": "Sí"}},
	)
	return m
}

// Timbrado extiende Basic con los catálogos que usa la validación de comprobantes (spec 002).
func Timbrado() *Memory {
	m := Basic()
	moneda := func(c, dec string) Entry { return Entry{Clave: c, Attrs: map[string]string{"decimales": dec}} }
	uso := func(c, fisica, moral, regimenes string) Entry {
		return Entry{Clave: c, Attrs: map[string]string{"fisica": fisica, "moral": moral, "regimen_receptor": regimenes}}
	}
	m.Add(CodigoPostal, Entry{Clave: "64000"}, Entry{Clave: "86991"})
	m.Add(ClaveProdServ, Entry{Clave: "78101802"}, Entry{Clave: "24112700"}, Entry{Clave: "24131510"})
	m.Add(ClaveUnidad, Entry{Clave: "XBX"}, Entry{Clave: "KGM"})
	m.Add(Moneda, moneda("MXN", "2"), moneda("USD", "2"), moneda("XXX", "0"), moneda("JPY", "0"))
	m.Add(FormaPago, Entry{Clave: "01"}, Entry{Clave: "03"}, Entry{Clave: "99"})
	m.Add(MetodoPago, Entry{Clave: "PUE"}, Entry{Clave: "PPD"})
	m.Add(UsoCFDI,
		uso("G02", "Sí", "Sí", "601, 603, 606, 612, 616, 620, 621, 622, 623, 624, 625, 626"),
		uso("G03", "Sí", "Sí", "601, 603, 606, 612, 620, 621, 622, 623, 624, 625, 626"),
		uso("CP01", "Sí", "Sí", ""),
		uso("S01", "Sí", "Sí", ""),
	)
	m.Add(Exportacion, Entry{Clave: "01"}, Entry{Clave: "02"})
	m.Add(TipoRelacion, Entry{Clave: "01"}, Entry{Clave: "03"}, Entry{Clave: "04"}, Entry{Clave: "05"}, Entry{Clave: "06"}, Entry{Clave: "07"})
	m.Add(Periodicidad, Entry{Clave: "01"}, Entry{Clave: "04"})
	m.Add(Meses, Entry{Clave: "01"}, Entry{Clave: "12"})
	m.Add(Pais, Entry{Clave: "MEX"}, Entry{Clave: "USA"})
	m.Add(Estado, Entry{Clave: "MEX:NLE"}, Entry{Clave: "MEX:TAB"}, Entry{Clave: "MEX:HID"}, Entry{Clave: "USA:TX"})
	m.Add(Municipio, Entry{Clave: "NLE:039"})
	m.Add(Localidad, Entry{Clave: "NLE:07"})
	m.Add(Colonia, Entry{Clave: "64000:0001"})
	m.Add(ClaveUnidadPeso, Entry{Clave: "KGM"})
	m.Add(ClaveProdServCP,
		Entry{Clave: "24112700", Attrs: map[string]string{"material_peligroso": "0,1"}},
		Entry{Clave: "24131510", Attrs: map[string]string{"material_peligroso": "0,1"}},
		Entry{Clave: "12352104", Attrs: map[string]string{"material_peligroso": "1"}},
		Entry{Clave: "50202201", Attrs: map[string]string{"material_peligroso": "0"}},
	)
	m.Add(MaterialPeligroso, Entry{Clave: "1203"})
	m.Add(TipoEmbalaje, Entry{Clave: "4H2"})
	m.Add(TipoPermiso, Entry{Clave: "TPAF01"})
	m.Add(ConfigAutotransp,
		Entry{Clave: "T3S2", Attrs: map[string]string{"remolque": "1"}},
		Entry{Clave: "C2", Attrs: map[string]string{"remolque": "0"}},
		Entry{Clave: "VL", Attrs: map[string]string{"remolque": "0,1"}},
	)
	m.Add(SubTipoRem, Entry{Clave: "CTR004"})
	m.Add(FiguraTransporte, Entry{Clave: "01"}, Entry{Clave: "02"}, Entry{Clave: "03"})
	m.Add(CveTransporte, Entry{Clave: "01"})
	m.Add(RegimenAduanero, Entry{Clave: "IMD"}, Entry{Clave: "EXD"})
	m.Add(ParteTransporte, Entry{Clave: "PT01"})
	m.Add(DocumentoAduanero, Entry{Clave: "01"})
	return m
}

// Nomina extiende Timbrado con los catálogos del recibo de nómina (spec 004).
func Nomina() *Memory {
	m := Timbrado()
	claves := func(cat string, cs ...string) {
		for _, c := range cs {
			m.Add(cat, Entry{Clave: c})
		}
	}
	m.Add(RegimenFiscal, Entry{Clave: "605", Descripcion: "Sueldos y Salarios e Ingresos Asimilados a Salarios",
		Attrs: map[string]string{"fisica": "Sí", "moral": "No"}})
	m.Add(UsoCFDI, Entry{Clave: "CN01", Attrs: map[string]string{"fisica": "Sí", "moral": "No", "regimen_receptor": "605"}})
	claves(ClaveProdServ, "84111505")
	claves(TipoNomina, "O", "E")
	claves(TipoContrato, "01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "99")
	claves(TipoJornada, "01", "02", "03", "99")
	claves(TipoRegimen, "02", "03", "04", "05", "06", "07", "08", "09", "10", "11", "12", "13", "99")
	claves(RiesgoPuesto, "1", "2", "3", "4", "5", "99")
	claves(PeriodicidadPago, "01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "99")
	claves(Banco, "002", "012", "014", "072")
	claves(TipoPercepcion, "001", "002", "014", "019", "022", "023", "025", "039", "044", "045")
	claves(TipoDeduccion, "001", "002", "004", "006")
	claves(TipoOtroPago, "001", "002", "003", "004", "999")
	claves(TipoIncapacidad, "01", "02", "03", "04")
	claves(TipoHoras, "01", "02", "03")
	claves(OrigenRecurso, "IP", "IF", "IM")
	return m
}
