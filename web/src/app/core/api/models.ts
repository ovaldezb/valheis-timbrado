// Tipos del contrato specs/003-admin-api/contracts/admin.openapi.yaml

export type TipoDocumento = 'ingreso_carta_porte' | 'ingreso' | 'pago' | 'egreso' | 'nomina';

export const TIPOS: readonly { readonly clave: TipoDocumento; readonly nombre: string }[] = [
  { clave: 'ingreso_carta_porte', nombre: 'Ingreso con Carta Porte' },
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
