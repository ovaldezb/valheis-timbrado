// Tipos del contrato specs/003-admin-api/contracts/admin.openapi.yaml

export type TipoDocumento =
  'ingreso_carta_porte' | 'traslado_carta_porte' | 'ingreso' | 'pago' | 'egreso' | 'nomina';

export const TIPOS: readonly { readonly clave: TipoDocumento; readonly nombre: string }[] = [
  { clave: 'ingreso_carta_porte', nombre: 'Ingreso con Carta Porte' },
  { clave: 'traslado_carta_porte', nombre: 'Traslado con Carta Porte' },
  { clave: 'ingreso', nombre: 'Ingreso' },
  { clave: 'pago', nombre: 'Recepción de pagos' },
  { clave: 'egreso', nombre: 'Nota de crédito' },
  { clave: 'nomina', nombre: 'Nómina' },
];

export type Series = Partial<Record<TipoDocumento, string | null>>;

export interface Page<T> {
  readonly items: readonly T[];
  readonly next_cursor?: string | null;
}

export interface Certificado {
  readonly numero: string;
  readonly valido_desde: string;
  readonly valido_hasta: string;
  readonly activo?: boolean;
}

export interface Completitud {
  readonly completo: boolean;
  readonly motivos: readonly string[];
}

export interface Emisor {
  readonly rfc: string;
  readonly persona: 'fisica' | 'moral';
  readonly nombre: string;
  readonly regimen_fiscal?: string | null;
  readonly codigo_postal: string;
  readonly series: Series;
  readonly registro_patronal?: string | null;
  readonly active: boolean;
  readonly certificados?: readonly Certificado[];
  readonly completitud: Partial<Record<TipoDocumento, Completitud>>;
  readonly advertencias?: readonly string[];
  readonly version: number;
  readonly created_at?: string;
  readonly updated_at?: string;
}

export interface EmisorCreate {
  rfc: string;
  nombre: string;
  regimen_fiscal?: string | null;
  codigo_postal: string;
  series?: Series;
  registro_patronal?: string | null;
}

export interface EmisorPatch {
  version: number;
  nombre?: string;
  regimen_fiscal?: string | null;
  codigo_postal?: string;
  series?: Series;
  registro_patronal?: string | null;
  active?: boolean;
}

/** La llave y la contraseña viajan a SW y no se guardan (spec 003). */
export interface CsdUpload {
  cer_base64: string;
  key_base64: string;
  password: string;
}

export interface Impuesto {
  tipo: 'traslado' | 'retencion';
  impuesto: '001' | '002' | '003';
  tipo_factor: 'Tasa' | 'Cuota' | 'Exento';
  tasa_o_cuota?: string | null;
}

export interface PlantillaCreate {
  clave: string;
  clave_prod_serv: string;
  clave_unidad: string;
  unidad?: string | null;
  descripcion: string;
  objeto_imp: string;
  impuestos: Impuesto[];
}

export interface Plantilla extends PlantillaCreate {
  readonly rfc: string;
  readonly active: boolean;
  readonly version: number;
}

export interface PlantillaPatch {
  version: number;
  clave_prod_serv?: string;
  clave_unidad?: string;
  unidad?: string | null;
  descripcion?: string;
  objeto_imp?: string;
  impuestos?: Impuesto[];
  active?: boolean;
}

export interface Serie {
  readonly serie: string;
  readonly tipos?: readonly string[];
  readonly siguiente: number;
  readonly asignados: number;
  readonly ultimo_uso?: string | null;
}

export interface Tenant {
  readonly id: string;
  readonly name: string;
  readonly emisores: readonly string[];
  readonly active: boolean;
  readonly version: number;
  readonly created_at?: string;
  readonly updated_at?: string;
}

export interface TenantCreate {
  id: string;
  name: string;
  emisores: string[];
}

export interface TenantPatch {
  version: number;
  name?: string;
  emisores?: string[];
  active?: boolean;
}

export interface Token {
  readonly last4: string;
  readonly active: boolean;
  readonly created_at: string;
  readonly revoked_at?: string | null;
}

/** Solo en la respuesta de emisión: el valor no se vuelve a mostrar. */
export interface IssuedToken extends Token {
  readonly token: string;
}

export interface AuditRecord {
  readonly id: string;
  readonly at: string;
  readonly actor: string;
  readonly action: string;
  readonly resource: string;
  readonly result: 'ok' | 'denied' | 'error';
  readonly before?: unknown;
  readonly after?: unknown;
  readonly correlation_id: string;
}

export interface AuditQuery {
  resource?: string;
  actor?: string;
  action?: string;
  from?: string;
  to?: string;
  cursor?: string;
  limit?: number;
}

export interface Saldo {
  readonly timbres_disponibles: number;
  readonly timbres_usados?: number;
  readonly ilimitado: boolean;
  readonly consultado_at: string;
}

export interface FieldError {
  readonly path: string;
  readonly reason: string;
  readonly expected?: string;
}

// --- Spec 007: control de operación y facturación ---

export type Responsable = 'cliente' | 'configuracion' | 'pac' | 'plataforma';

export interface Evento {
  readonly tenant_id: string;
  /** Solo en las cancelaciones (spec 009). */
  readonly operacion?: 'cancelacion';
  readonly evento: string;
  readonly estatus: 'exito' | 'error' | 'pendiente';
  readonly solicitada_at: string;
  readonly timbrada_at?: string;
  readonly rfc_emisor?: string;
  readonly rfc_receptor?: string;
  readonly tipo?: string;
  readonly serie?: string;
  readonly folio?: number;
  readonly uuid?: string;
  readonly total?: string;
  readonly moneda?: string;
  readonly correlation_id?: string;
  readonly llave?: string;
  readonly referencia?: string;
  readonly latencia_pac_ms?: number;
  readonly duracion_ms?: number;
  readonly token_last4?: string;
  readonly origen?: { readonly ip?: string; readonly user_agent?: string };
  readonly responsable?: Responsable;
  readonly error?: {
    readonly origen?: string;
    readonly tipo?: string;
    readonly codigo?: string;
    readonly mensaje?: string;
    readonly detalle?: string;
  };
}

export type Operacion = 'timbrado' | 'cancelacion';

export interface EventosQuery {
  tenant?: string;
  emisor?: string;
  evento?: string;
  responsable?: Responsable;
  codigo?: string;
  uuid?: string;
  correlation_id?: string;
  llave?: string;
  referencia?: string;
  operacion?: Operacion;
  from?: string;
  to?: string;
  cursor?: string;
  limit?: number;
}

export interface ResumenOperacion {
  readonly desde: string;
  readonly hasta: string;
  readonly solicitudes: number;
  readonly timbrados: number;
  readonly fallos: number;
  readonly por_responsable: Readonly<Record<string, number>>;
  readonly latencia_pac: { readonly p50_ms: number; readonly p95_ms: number };
  readonly errores: readonly {
    readonly codigo: string;
    readonly responsable: Responsable;
    readonly mensaje: string;
    readonly cantidad: number;
    readonly ultimo_at: string;
  }[];
  readonly por_tenant: readonly {
    readonly tenant_id: string;
    readonly solicitudes: number;
    readonly timbrados: number;
    readonly fallos: number;
  }[];
  /** Eventos de cancelación del periodo; no cuentan como solicitudes ni como fallos (spec 009). */
  readonly cancelaciones: {
    readonly solicitadas: number;
    readonly canceladas: number;
    readonly rechazadas: number;
    readonly pendientes: number;
  };
}

// --- Spec 012: tendencia ---

/** Conteos de un día o una hora. `completo` es falso en el que está en curso. */
export interface PuntoTendencia {
  readonly inicio: string;
  readonly solicitudes: number;
  readonly timbrados: number;
  readonly fallos: number;
  readonly latencia_p95_ms: number | null;
  readonly completo: boolean;
}

/** Serie sin huecos del periodo, por día u hora de la Ciudad de México. */
export interface Tendencia {
  readonly desde: string;
  readonly hasta: string;
  readonly por: 'dia' | 'hora';
  readonly puntos: readonly PuntoTendencia[];
}

export interface Tarifa {
  readonly tenant_id: string;
  readonly vigente_desde: string;
  readonly precio_unitario: string;
  readonly iva_tasa: string;
  readonly actor: string;
  readonly created_at: string;
}

export interface TarifaInput {
  vigente_desde: string;
  precio_unitario: string;
  iva_tasa?: string;
}

export interface CuentaTenant {
  readonly tenant_id: string;
  readonly nombre: string;
  readonly timbres: number;
  readonly tarifa: {
    readonly vigente_desde: string;
    readonly precio_unitario: string;
    readonly iva_tasa: string;
  } | null;
  readonly subtotal: string;
  readonly iva: string;
  readonly total: string;
  readonly avisos: readonly string[];
  readonly desglose: readonly {
    readonly emisor: string;
    readonly tipo: string;
    readonly cantidad: number;
  }[];
}

export interface EstadoCuenta {
  readonly periodo: string;
  readonly desde: string;
  readonly hasta: string;
  readonly moneda: 'MXN';
  readonly tenants: readonly CuentaTenant[];
  readonly totales: {
    readonly timbres: number;
    readonly subtotal: string;
    readonly iva: string;
    readonly total: string;
  };
  readonly conciliacion?: {
    readonly facturables: number;
    readonly consumidos_pac: number | null;
    readonly diferencia: number | null;
    readonly lecturas: string;
    readonly nota: string;
  };
  readonly cierre: {
    readonly cerrado_at: string;
    /** Solo para el super administrador. */
    readonly actor?: string;
    readonly sha256?: string;
  } | null;
  readonly diferencias: readonly string[];
  readonly calculado_at: string;
}

export interface Corte {
  readonly periodo: string;
  readonly sha256: string;
  readonly actor: string;
  readonly cerrado_at: string;
}

// --- Spec 013: portal con roles ---

export type Rol = 'super_admin' | 'admin';

/** internal/acceso/acceso.go */
export type Permiso =
  | 'perfil.ver'
  | 'operacion.ver'
  | 'reportes.ver'
  | 'facturacion.ver'
  | 'facturacion.cerrar'
  | 'tenant.ver'
  | 'tenant.listar'
  | 'tenant.editar'
  | 'tarifa.administrar'
  | 'token.administrar'
  | 'emisor.ver'
  | 'emisor.editar'
  | 'csd.cargar'
  | 'csd.desactivar'
  | 'saldo.ver'
  | 'auditoria.ver'
  | 'usuario.administrar';

/** Quién entró y qué puede hacer. */
export interface Yo {
  readonly id: string;
  readonly email: string;
  readonly nombre: string;
  readonly rol: Rol;
  readonly permisos: readonly Permiso[];
  /** Solo en el administrador de un cliente. */
  readonly tenant: {
    readonly id: string;
    readonly nombre: string;
    readonly emisores: readonly string[];
  } | null;
}

export interface Usuario {
  readonly id: string;
  readonly email: string;
  readonly nombre: string;
  readonly rol: Rol;
  readonly tenant_id?: string;
  readonly active: boolean;
  readonly version: number;
  readonly created_at: string;
}

export interface UsuarioCreate {
  email: string;
  nombre: string;
  rol: Rol;
  tenant_id: string;
}

export interface UsuarioPatch {
  version: number;
  nombre?: string;
  rol?: Rol;
  tenant_id?: string;
  active?: boolean;
}

export interface Conteo {
  readonly solicitudes: number;
  readonly timbrados: number;
  readonly fallos: number;
}

export interface Renglon {
  readonly clave: string;
  readonly actual: Conteo;
  readonly anterior: Conteo;
}

/** [desde, hasta) contra el periodo anterior de la misma duración. */
export interface Reporte {
  readonly desde: string;
  readonly hasta: string;
  readonly anterior_desde: string;
  readonly actual: Conteo;
  readonly anterior: Conteo;
  readonly por_tenant: readonly Renglon[];
  readonly por_emisor: readonly Renglon[];
  readonly por_tipo: readonly Renglon[];
  readonly errores: ResumenOperacion['errores'];
}

/** Acota una consulta; el administrador de un cliente siempre queda en su tenant. */
export interface Alcance {
  tenant?: string;
  emisor?: string;
}
