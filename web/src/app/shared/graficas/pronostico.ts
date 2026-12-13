import type { PuntoTendencia } from '../../core/api/models';
import { ajustar, sumar, type Estimacion, type Regresion } from './regresion';

/** Qué se proyecta con la serie por día de la operación (spec 012). Funciones puras. */

const DIA_MS = 86_400_000;
const MES = new Intl.DateTimeFormat('es-MX', {
  timeZone: 'America/Mexico_City',
  month: 'long',
  year: 'numeric',
});
/** Más allá de esto, una recta ya no dice nada útil. */
export const MAX_DIAS_ALCANCE = 180;

/** Quita los días previos a la primera solicitud: el ambiente aún no operaba, no es tendencia. */
export function desdeElInicio(ps: readonly PuntoTendencia[]): readonly PuntoTendencia[] {
  const i = ps.findIndex((p) => p.solicitudes > 0);
  return i < 0 ? [] : ps.slice(i);
}

/** Los últimos `dias` completos, más el que está en curso. */
export function ultimos(ps: readonly PuntoTendencia[], dias: number): readonly PuntoTendencia[] {
  const completos = ps.filter((p) => p.completo).length;
  return ps.slice(Math.max(0, completos - dias));
}

/** Ajusta la regresión de una medida con los días completos que sí tienen dato. */
export function modelo(
  ps: readonly PuntoTendencia[],
  medida: (p: PuntoTendencia) => number | null,
): Regresion | null {
  return ajustar(
    ps.flatMap((p, x) => {
      const y = p.completo ? medida(p) : null;
      return y === null ? [] : [{ x, y }];
    }),
  );
}

export type Rumbo = 'alza' | 'baja' | 'estable';

export function rumbo(r: Regresion): Rumbo {
  if (!r.significativa) return 'estable';
  return r.pendiente > 0 ? 'alza' : 'baja';
}

export interface CierreMes {
  /** "diciembre de 2026" */
  readonly mes: string;
  readonly llevan: number;
  readonly estimado: Estimacion;
}

/**
 * Timbres con los que cerraría el mes en curso: lo timbrado más la proyección de los días que faltan.
 * `todos` trae el mes completo aunque la gráfica muestre menos; `visibles` son los del modelo.
 */
export function cierreDelMes(
  todos: readonly PuntoTendencia[],
  visibles: readonly PuntoTendencia[],
  m: Regresion,
): CierreMes | null {
  const ultimo = visibles[visibles.length - 1];
  if (!ultimo) return null;
  const x0 = visibles.filter((p) => p.completo).length;
  const fecha = (x: number) =>
    new Date(Date.parse(ultimo.inicio) + (x - (visibles.length - 1)) * DIA_MS);
  const mes = MES.format(fecha(x0));
  const llevan = todos
    .filter((p) => MES.format(new Date(p.inicio)) === mes)
    .reduce((a, p) => a + p.timbrados, 0);
  const faltan: number[] = [];
  for (let x = x0; MES.format(fecha(x)) === mes; x++) faltan.push(x);
  const e = sumar(m, faltan);
  const hoy = visibles[x0]?.timbrados ?? 0;
  // Lo timbrado hoy ya está en `llevan`: de la proyección de hoy solo cuenta lo que falta.
  const total = (v: number) => Math.max(llevan, llevan - hoy + v);
  return {
    mes,
    llevan,
    estimado: { valor: total(e.valor), min: total(e.min), max: total(e.max) },
  };
}

/** Día en que se acabaría el saldo del PAC al ritmo proyectado; null si alcanza para más de 180 días. */
export function alcanceDelSaldo(
  saldo: number,
  visibles: readonly PuntoTendencia[],
  m: Regresion,
): { readonly dias: number; readonly fecha: Date } | null {
  const ultimo = visibles[visibles.length - 1];
  if (!ultimo) return null;
  const x0 = visibles.filter((p) => p.completo).length;
  const hoy = visibles[x0]?.timbrados ?? 0;
  let queda = saldo;
  for (let i = 0; i < MAX_DIAS_ALCANCE; i++) {
    const v = sumar(m, [x0 + i]).valor;
    queda -= i === 0 ? Math.max(0, v - hoy) : v;
    if (queda <= 0) {
      const dia = Date.parse(ultimo.inicio) + (x0 + i - (visibles.length - 1)) * DIA_MS;
      return { dias: i, fecha: new Date(dia) };
    }
  }
  return null;
}
