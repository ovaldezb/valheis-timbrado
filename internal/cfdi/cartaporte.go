package cfdi

// CartaPorte es el complemento Carta Porte 3.1. Solo se acepta autotransporte: los nodos de
// transporte marítimo, aéreo y ferroviario son NoSoportado.
type CartaPorte struct {
	Xmlns string `xml:"xmlns:cartaporte31,attr"`

	Version              string `xml:"Version,attr"`
	IdCCP                string `xml:"IdCCP,attr"`
	TranspInternac       string `xml:"TranspInternac,attr"`
	EntradaSalidaMerc    string `xml:"EntradaSalidaMerc,attr,omitempty"`
	PaisOrigenDestino    string `xml:"PaisOrigenDestino,attr,omitempty"`
	ViaEntradaSalida     string `xml:"ViaEntradaSalida,attr,omitempty"`
	TotalDistRec         string `xml:"TotalDistRec,attr,omitempty"`
	RegistroISTMO        string `xml:"RegistroISTMO,attr,omitempty"`
	UbicacionPoloOrigen  string `xml:"UbicacionPoloOrigen,attr,omitempty"`
	UbicacionPoloDestino string `xml:"UbicacionPoloDestino,attr,omitempty"`

	RegimenesAduaneros *RegimenesAduaneros `xml:"cartaporte31:RegimenesAduaneros"`
	Ubicaciones        *Ubicaciones        `xml:"cartaporte31:Ubicaciones"`
	Mercancias         *Mercancias         `xml:"cartaporte31:Mercancias"`
	FiguraTransporte   *FiguraTransporte   `xml:"cartaporte31:FiguraTransporte"`
}

type RegimenesAduaneros struct {
	RegimenAduaneroCCP []RegimenAduaneroCCP `xml:"cartaporte31:RegimenAduaneroCCP"`
}

type RegimenAduaneroCCP struct {
	RegimenAduanero string `xml:"RegimenAduanero,attr"`
}

type Ubicaciones struct {
	Ubicacion []Ubicacion `xml:"cartaporte31:Ubicacion"`
}

type Ubicacion struct {
	TipoUbicacion               string `xml:"TipoUbicacion,attr"`
	IDUbicacion                 string `xml:"IDUbicacion,attr,omitempty"`
	RFCRemitenteDestinatario    string `xml:"RFCRemitenteDestinatario,attr"`
	NombreRemitenteDestinatario string `xml:"NombreRemitenteDestinatario,attr,omitempty"`
	NumRegIdTrib                string `xml:"NumRegIdTrib,attr,omitempty"`
	ResidenciaFiscal            string `xml:"ResidenciaFiscal,attr,omitempty"`
	NumEstacion                 string `xml:"NumEstacion,attr,omitempty"`
	NombreEstacion              string `xml:"NombreEstacion,attr,omitempty"`
	NavegacionTrafico           string `xml:"NavegacionTrafico,attr,omitempty"`
	FechaHoraSalidaLlegada      string `xml:"FechaHoraSalidaLlegada,attr"`
	TipoEstacion                string `xml:"TipoEstacion,attr,omitempty"`
	DistanciaRecorrida          string `xml:"DistanciaRecorrida,attr,omitempty"`

	Domicilio *Domicilio `xml:"cartaporte31:Domicilio"`
}

type Domicilio struct {
	Calle          string `xml:"Calle,attr,omitempty"`
	NumeroExterior string `xml:"NumeroExterior,attr,omitempty"`
	NumeroInterior string `xml:"NumeroInterior,attr,omitempty"`
	Colonia        string `xml:"Colonia,attr,omitempty"`
	Localidad      string `xml:"Localidad,attr,omitempty"`
	Referencia     string `xml:"Referencia,attr,omitempty"`
	Municipio      string `xml:"Municipio,attr,omitempty"`
	Estado         string `xml:"Estado,attr"`
	Pais           string `xml:"Pais,attr"`
	CodigoPostal   string `xml:"CodigoPostal,attr"`
}

type Mercancias struct {
	PesoBrutoTotal                        string `xml:"PesoBrutoTotal,attr"`
	UnidadPeso                            string `xml:"UnidadPeso,attr"`
	PesoNetoTotal                         string `xml:"PesoNetoTotal,attr,omitempty"`
	NumTotalMercancias                    string `xml:"NumTotalMercancias,attr"`
	CargoPorTasacion                      string `xml:"CargoPorTasacion,attr,omitempty"`
	LogisticaInversaRecoleccionDevolucion string `xml:"LogisticaInversaRecoleccionDevolucion,attr,omitempty"`

	Mercancia             []Mercancia     `xml:"cartaporte31:Mercancia"`
	Autotransporte        *Autotransporte `xml:"cartaporte31:Autotransporte"`
	TransporteMaritimo    *NoSoportado    `xml:"cartaporte31:TransporteMaritimo"`
	TransporteAereo       *NoSoportado    `xml:"cartaporte31:TransporteAereo"`
	TransporteFerroviario *NoSoportado    `xml:"cartaporte31:TransporteFerroviario"`
}

type Mercancia struct {
	BienesTransp                       string `xml:"BienesTransp,attr"`
	ClaveSTCC                          string `xml:"ClaveSTCC,attr,omitempty"`
	Descripcion                        string `xml:"Descripcion,attr"`
	Cantidad                           string `xml:"Cantidad,attr"`
	ClaveUnidad                        string `xml:"ClaveUnidad,attr"`
	Unidad                             string `xml:"Unidad,attr,omitempty"`
	Dimensiones                        string `xml:"Dimensiones,attr,omitempty"`
	MaterialPeligroso                  string `xml:"MaterialPeligroso,attr,omitempty"`
	CveMaterialPeligroso               string `xml:"CveMaterialPeligroso,attr,omitempty"`
	Embalaje                           string `xml:"Embalaje,attr,omitempty"`
	DescripEmbalaje                    string `xml:"DescripEmbalaje,attr,omitempty"`
	SectorCOFEPRIS                     string `xml:"SectorCOFEPRIS,attr,omitempty"`
	NombreIngredienteActivo            string `xml:"NombreIngredienteActivo,attr,omitempty"`
	NomQuimico                         string `xml:"NomQuimico,attr,omitempty"`
	DenominacionGenericaProd           string `xml:"DenominacionGenericaProd,attr,omitempty"`
	DenominacionDistintivaProd         string `xml:"DenominacionDistintivaProd,attr,omitempty"`
	Fabricante                         string `xml:"Fabricante,attr,omitempty"`
	FechaCaducidad                     string `xml:"FechaCaducidad,attr,omitempty"`
	LoteMedicamento                    string `xml:"LoteMedicamento,attr,omitempty"`
	FormaFarmaceutica                  string `xml:"FormaFarmaceutica,attr,omitempty"`
	CondicionesEspTransp               string `xml:"CondicionesEspTransp,attr,omitempty"`
	RegistroSanitarioFolioAutorizacion string `xml:"RegistroSanitarioFolioAutorizacion,attr,omitempty"`
	PermisoImportacion                 string `xml:"PermisoImportacion,attr,omitempty"`
	FolioImpoVUCEM                     string `xml:"FolioImpoVUCEM,attr,omitempty"`
	NumCAS                             string `xml:"NumCAS,attr,omitempty"`
	RazonSocialEmpImp                  string `xml:"RazonSocialEmpImp,attr,omitempty"`
	NumRegSanPlagCOFEPRIS              string `xml:"NumRegSanPlagCOFEPRIS,attr,omitempty"`
	DatosFabricante                    string `xml:"DatosFabricante,attr,omitempty"`
	DatosFormulador                    string `xml:"DatosFormulador,attr,omitempty"`
	DatosMaquila                       string `xml:"DatosMaquila,attr,omitempty"`
	UsoAutorizado                      string `xml:"UsoAutorizado,attr,omitempty"`
	PesoEnKg                           string `xml:"PesoEnKg,attr"`
	ValorMercancia                     string `xml:"ValorMercancia,attr,omitempty"`
	Moneda                             string `xml:"Moneda,attr,omitempty"`
	FraccionArancelaria                string `xml:"FraccionArancelaria,attr,omitempty"`
	UUIDComercioExt                    string `xml:"UUIDComercioExt,attr,omitempty"`
	TipoMateria                        string `xml:"TipoMateria,attr,omitempty"`
	DescripcionMateria                 string `xml:"DescripcionMateria,attr,omitempty"`

	DocumentacionAduanera []DocumentacionAduanera `xml:"cartaporte31:DocumentacionAduanera"`
	GuiasIdentificacion   []GuiasIdentificacion   `xml:"cartaporte31:GuiasIdentificacion"`
	CantidadTransporta    []CantidadTransporta    `xml:"cartaporte31:CantidadTransporta"`
	DetalleMercancia      *DetalleMercancia       `xml:"cartaporte31:DetalleMercancia"`
}

type DocumentacionAduanera struct {
	TipoDocumento    string `xml:"TipoDocumento,attr"`
	NumPedimento     string `xml:"NumPedimento,attr,omitempty"`
	IdentDocAduanero string `xml:"IdentDocAduanero,attr,omitempty"`
	RFCImpo          string `xml:"RFCImpo,attr,omitempty"`
}

type GuiasIdentificacion struct {
	NumeroGuiaIdentificacion  string `xml:"NumeroGuiaIdentificacion,attr"`
	DescripGuiaIdentificacion string `xml:"DescripGuiaIdentificacion,attr"`
	PesoGuiaIdentificacion    string `xml:"PesoGuiaIdentificacion,attr"`
}

type CantidadTransporta struct {
	Cantidad       string `xml:"Cantidad,attr"`
	IDOrigen       string `xml:"IDOrigen,attr"`
	IDDestino      string `xml:"IDDestino,attr"`
	CvesTransporte string `xml:"CvesTransporte,attr,omitempty"`
}

type DetalleMercancia struct {
	UnidadPesoMerc string `xml:"UnidadPesoMerc,attr"`
	PesoBruto      string `xml:"PesoBruto,attr"`
	PesoNeto       string `xml:"PesoNeto,attr"`
	PesoTara       string `xml:"PesoTara,attr"`
	NumPiezas      string `xml:"NumPiezas,attr,omitempty"`
}

type Autotransporte struct {
	PermSCT       string `xml:"PermSCT,attr"`
	NumPermisoSCT string `xml:"NumPermisoSCT,attr"`

	IdentificacionVehicular *IdentificacionVehicular `xml:"cartaporte31:IdentificacionVehicular"`
	Seguros                 *Seguros                 `xml:"cartaporte31:Seguros"`
	Remolques               *Remolques               `xml:"cartaporte31:Remolques"`
}

type IdentificacionVehicular struct {
	ConfigVehicular    string `xml:"ConfigVehicular,attr"`
	PesoBrutoVehicular string `xml:"PesoBrutoVehicular,attr"`
	PlacaVM            string `xml:"PlacaVM,attr"`
	AnioModeloVM       string `xml:"AnioModeloVM,attr"`
}

type Seguros struct {
	AseguraRespCivil   string `xml:"AseguraRespCivil,attr"`
	PolizaRespCivil    string `xml:"PolizaRespCivil,attr"`
	AseguraMedAmbiente string `xml:"AseguraMedAmbiente,attr,omitempty"`
	PolizaMedAmbiente  string `xml:"PolizaMedAmbiente,attr,omitempty"`
	AseguraCarga       string `xml:"AseguraCarga,attr,omitempty"`
	PolizaCarga        string `xml:"PolizaCarga,attr,omitempty"`
	PrimaSeguro        string `xml:"PrimaSeguro,attr,omitempty"`
}

type Remolques struct {
	Remolque []Remolque `xml:"cartaporte31:Remolque"`
}

type Remolque struct {
	SubTipoRem string `xml:"SubTipoRem,attr"`
	Placa      string `xml:"Placa,attr"`
}

type FiguraTransporte struct {
	TiposFigura []TiposFigura `xml:"cartaporte31:TiposFigura"`
}

type TiposFigura struct {
	TipoFigura             string `xml:"TipoFigura,attr"`
	RFCFigura              string `xml:"RFCFigura,attr,omitempty"`
	NumLicencia            string `xml:"NumLicencia,attr,omitempty"`
	NombreFigura           string `xml:"NombreFigura,attr"`
	NumRegIdTribFigura     string `xml:"NumRegIdTribFigura,attr,omitempty"`
	ResidenciaFiscalFigura string `xml:"ResidenciaFiscalFigura,attr,omitempty"`

	PartesTransporte []PartesTransporte `xml:"cartaporte31:PartesTransporte"`
	Domicilio        *Domicilio         `xml:"cartaporte31:Domicilio"`
}

type PartesTransporte struct {
	ParteTransporte string `xml:"ParteTransporte,attr"`
}
