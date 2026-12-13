import type { Certificado, Emisor } from '../core/api/models';

/** Vigencia de los CSD de un RFC (spec 013). Funciones puras. */

const DIA_MS = 86_400_000;
/** El mismo aviso que internal/admin: AvisoVencimiento. */
export const DIAS_AVISO = 30;

export type EstadoCsd = 'sin' | 'vencido' | 'por_vencer' | 'vigente';

export interface Vigencia {
  readonly estado: EstadoCsd;
  /** El certificado que vence más tarde: con ese se timbra. */
  readonly cert: Certificado | null;
  /** Días completos que le quedan; negativo si ya venció. */
  readonly dias: number;
  /** Parte de la vida del certificado ya transcurrida, de 0 a 1. */
  readonly avance: number;
}

export function vigencia(certs: readonly Certificado[] | undefined, ahora: number): Vigencia {
  let cert: Certificado | null = null;
  for (const c of certs ?? []) {
    if (!cert || Date.parse(c.valido_hasta) > Date.parse(cert.valido_hasta)) cert = c;
  }
  if (!cert) return { estado: 'sin', cert, dias: 0, avance: 0 };
  const desde = Date.parse(cert.valido_desde);
  const hasta = Date.parse(cert.valido_hasta);
  const dias = Math.floor((hasta - ahora) / DIA_MS);
  return {
    estado: hasta <= ahora ? 'vencido' : dias <= DIAS_AVISO ? 'por_vencer' : 'vigente',
    cert,
    dias,
    avance: Math.min(1, Math.max(0, (ahora - desde) / (hasta - desde))),
  };
}

export interface CsdDeEmisor extends Vigencia {
  readonly emisor: Emisor;
}

const URGENCIA: Record<EstadoCsd, number> = { vencido: 0, por_vencer: 1, sin: 2, vigente: 3 };

/** Los RFC activos, del que urge renovar al que menos. */
export function porUrgencia(emisores: readonly Emisor[], ahora: number): CsdDeEmisor[] {
  return emisores
    .filter((e) => e.active)
    .map((emisor) => ({ emisor, ...vigencia(emisor.certificados, ahora) }))
    .sort(
      (a, b) =>
        URGENCIA[a.estado] - URGENCIA[b.estado] ||
        a.dias - b.dias ||
        a.emisor.rfc.localeCompare(b.emisor.rfc),
    );
}

/** "Vence en 12 días", "Venció hace 1 día"… */
export function plazo(v: Vigencia): string {
  const n = (d: number) => `${d.toLocaleString('es-MX')} ${d === 1 ? 'día' : 'días'}`;
  switch (v.estado) {
    case 'sin':
      return 'Sin certificado';
    case 'vencido':
      return v.dias === -1 ? 'Venció hoy' : `Venció hace ${n(-v.dias - 1)}`;
    default:
      return v.dias === 0 ? 'Vence hoy' : `Vence en ${n(v.dias)}`;
  }
}
