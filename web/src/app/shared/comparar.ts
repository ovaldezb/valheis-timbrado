import type { Conteo, Reporte } from '../core/api/models';

/** Comparaciones de un periodo contra el anterior (spec 013). Funciones puras. */

const DIA_MS = 86_400_000;
/** La Ciudad de México es UTC-6 todo el año. */
const CDMX_MS = 6 * 3_600_000;

/**
 * Los últimos `dias` días completos. Hoy queda fuera: compararlo a medias contra un día entero haría
 * ver una caída que no existe. Con múltiplos de 7 los dos periodos traen los mismos días de la semana.
 */
export function ultimosDias(
  dias: number,
  ahora: number,
): { readonly from: string; readonly to: string } {
  const hoy = Math.floor((ahora - CDMX_MS) / DIA_MS) * DIA_MS + CDMX_MS;
  return {
    from: new Date(hoy - dias * DIA_MS).toISOString(),
    to: new Date(hoy).toISOString(),
  };
}

/** Cambio relativo (0.12 = 12 % más); null si antes no había nada con qué comparar. */
export function cambio(actual: number, anterior: number): number | null {
  return anterior > 0 ? (actual - anterior) / anterior : null;
}

/** "12 % más", "3 % menos", "igual"; null si no se puede comparar. */
export function enPalabras(c: number | null): string | null {
  if (c === null) return null;
  const p = Math.round(Math.abs(c) * 100);
  return p === 0 ? 'igual' : `${p.toLocaleString('es-MX')} % ${c > 0 ? 'más' : 'menos'}`;
}

/** Parte de las solicitudes que terminó en timbre, de 0 a 1; null sin solicitudes. */
export function exito(c: Conteo): number | null {
  return c.solicitudes ? c.timbrados / c.solicitudes : null;
}

export interface CambioDeExito {
  /** Puntos porcentuales: +2.1 es mejora. */
  readonly puntos: number;
  /** El cambio se distingue del azar con 95 % de confianza (dos proporciones). */
  readonly significativo: boolean;
}

export function cambioDeExito(a: Conteo, b: Conteo): CambioDeExito | null {
  const pa = exito(a);
  const pb = exito(b);
  if (pa === null || pb === null) return null;
  const p = (a.timbrados + b.timbrados) / (a.solicitudes + b.solicitudes);
  const error = Math.sqrt(p * (1 - p) * (1 / a.solicitudes + 1 / b.solicitudes));
  return {
    puntos: (pa - pb) * 100,
    significativo: error > 0 && Math.abs(pa - pb) / error > 1.96,
  };
}

/** Celda de CSV. Un texto que una hoja de cálculo tomaría por fórmula se neutraliza. */
function celda(v: string | number): string {
  const s = typeof v === 'string' && /^[=+\-@\t\r]/.test(v) ? `'${v}` : String(v);
  return /[",\r\n]/.test(s) ? `"${s.replaceAll('"', '""')}"` : s;
}

/** El reporte completo en un CSV que abre bien en Excel (BOM y CRLF). */
export function reporteCsv(r: Reporte): string {
  const conteo = (a: Conteo, b: Conteo) => [
    a.solicitudes,
    a.timbrados,
    a.fallos,
    b.solicitudes,
    b.timbrados,
    b.fallos,
  ];
  const filas: (string | number)[][] = [
    ['desde', r.desde, 'hasta', r.hasta, 'anterior desde', r.anterior_desde],
    [],
    [
      'desglose',
      'clave',
      'solicitudes',
      'timbrados',
      'fallos',
      'solicitudes antes',
      'timbrados antes',
      'fallos antes',
    ],
    ['total', '', ...conteo(r.actual, r.anterior)],
    ...r.por_tipo.map((x) => ['tipo', x.clave, ...conteo(x.actual, x.anterior)]),
    ...r.por_emisor.map((x) => ['rfc', x.clave, ...conteo(x.actual, x.anterior)]),
    ...r.por_tenant.map((x) => ['cliente', x.clave, ...conteo(x.actual, x.anterior)]),
    [],
    ['error', 'responsable', 'cantidad', 'mensaje'],
    ...r.errores.map((e) => [e.codigo, e.responsable, e.cantidad, e.mensaje]),
  ];
  return '﻿' + filas.map((f) => f.map(celda).join(',')).join('\r\n') + '\r\n';
}
