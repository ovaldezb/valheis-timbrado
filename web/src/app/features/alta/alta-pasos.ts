import type { Emisor, Tenant, TipoDocumento, Token } from '../../core/api/models';
import { vigencia } from '../../shared/vigencia';

/** Reglas del alta guiada (spec 013). Funciones puras. */

export type ClavePaso = 'cliente' | 'rfc' | 'series' | 'csd' | 'token' | 'acceso';

export const PASOS: readonly { readonly clave: ClavePaso; readonly nombre: string }[] = [
  { clave: 'cliente', nombre: 'Cliente' },
  { clave: 'rfc', nombre: 'RFC' },
  { clave: 'series', nombre: 'Series' },
  { clave: 'csd', nombre: 'Certificado' },
  { clave: 'token', nombre: 'Token' },
  { clave: 'acceso', nombre: 'Acceso al portal' },
];

export interface Expediente {
  readonly tenant: Tenant | null;
  readonly emisor: Emisor | null;
  readonly tokens: readonly Token[];
  readonly invitado: boolean;
}

/** Qué pasos ya quedaron, según lo que hay guardado: así se puede retomar un alta a medias. */
export function hechos(x: Expediente, ahora: number): ReadonlySet<ClavePaso> {
  const out = new Set<ClavePaso>();
  const { tenant, emisor } = x;
  if (tenant) out.add('cliente');
  if (tenant && emisor && tenant.emisores.includes(emisor.rfc)) out.add('rfc');
  if (emisor && Object.values(emisor.series).some((s) => s)) out.add('series');
  const csd = vigencia(emisor?.certificados, ahora).estado;
  if (csd === 'vigente' || csd === 'por_vencer') out.add('csd');
  if (x.tokens.some((t) => t.active)) out.add('token');
  if (x.invitado) out.add('acceso');
  return out;
}

/** "Transportes del Norte, S.A. de C.V." → "transportes-del-norte" */
export function idSugerido(nombre: string): string {
  return nombre
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/,?\s*s\.?\s*(a\.?|de r\.?\s*l\.?)(\s*de\s*c\.?\s*v\.?)?\s*$/, '')
    .replace(/[^a-z0-9]+/g, '-')
    .slice(0, 40)
    .replace(/^-+|-+$/g, '');
}

export const SERIES_SUGERIDAS: Record<TipoDocumento, string> = {
  ingreso: 'F',
  ingreso_carta_porte: 'CP',
  traslado_carta_porte: 'T',
  pago: 'P',
  egreso: 'NC',
  nomina: 'N',
};

/**
 * Folios iniciales por serie. Dos tipos pueden compartir serie, pero la serie lleva una sola
 * numeración: si se piden dos folios distintos, devuelve la serie en conflicto.
 */
export function foliosPorSerie(
  series: Record<TipoDocumento, string>,
  folios: Record<TipoDocumento, string>,
): { readonly folios: ReadonlyMap<string, number> } | { readonly conflicto: string } {
  const out = new Map<string, number>();
  for (const t of Object.keys(series) as TipoDocumento[]) {
    const serie = series[t].trim();
    const folio = Number(folios[t]);
    if (!serie || !folios[t]) continue;
    const previo = out.get(serie);
    if (previo !== undefined && previo !== folio) return { conflicto: serie };
    out.set(serie, folio);
  }
  return { folios: out };
}
