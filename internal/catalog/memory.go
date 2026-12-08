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
