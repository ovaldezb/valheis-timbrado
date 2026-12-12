/**
 * Regresión lineal por mínimos cuadrados para series por día (spec 012).
 *
 * El timbrado tiene un ritmo semanal fuerte (poco en fin de semana). Si se ignora, ese vaivén se
 * confunde con ruido y esconde la tendencia. Por eso la recta se ajusta junto con un nivel por día
 * de la semana: se centran x e y dentro de cada grupo (teorema de Frisch–Waugh) y la pendiente sale
 * de los residuos. Con `periodo = 1` es la regresión simple de siempre.
 *
 * Si la pendiente no se distingue de cero (95 %), no se usa: se proyecta el nivel, sin inventar una
 * tendencia.
 */

export interface Observacion {
  /** Posición en la serie (0, 1, 2…); puede haber huecos. */
  readonly x: number;
  readonly y: number;
}

export interface Regresion {
  readonly n: number;
  /** Cambio por paso (por día). */
  readonly pendiente: number;
  /** La pendiente se distingue de cero con 95 % de confianza. */
  readonly significativa: boolean;
  /** Parte de la variación que explica el modelo completo (0 a 1). */
  readonly r2: number;
  readonly mediaX: number;
  readonly mediaY: number;
  /** Uso interno de las estimaciones. */
  readonly grupos: ReadonlyMap<
    number,
    { readonly n: number; readonly x: number; readonly y: number }
  >;
  readonly periodo: number;
  readonly sxx: number;
  /** Desviación estándar de los residuos y sus grados de libertad. */
  readonly s: number;
  readonly gl: number;
}

export interface Estimacion {
  readonly valor: number;
  readonly min: number;
  readonly max: number;
}

/** Con menos observaciones no se afirma nada. */
export const MIN_OBSERVACIONES = 7;
/** Semanas completas que hacen falta para estimar el nivel de cada día. */
const MIN_POR_GRUPO = 3;
const CERO = 1e-9;

export function ajustar(obs: readonly Observacion[], periodo = 7): Regresion | null {
  const n = obs.length;
  if (n < MIN_OBSERVACIONES) return null;
  // Cada día de la semana necesita varias observaciones; si no, una sola recta.
  const p = n >= periodo * MIN_POR_GRUPO ? periodo : 1;

  const sumas = new Map<number, { n: number; x: number; y: number }>();
  for (const o of obs) {
    const g = sumas.get(o.x % p) ?? { n: 0, x: 0, y: 0 };
    sumas.set(o.x % p, { n: g.n + 1, x: g.x + o.x, y: g.y + o.y });
  }
  const grupos = new Map([...sumas].map(([k, g]) => [k, { n: g.n, x: g.x / g.n, y: g.y / g.n }]));

  const mediaX = media(obs.map((o) => o.x));
  const mediaY = media(obs.map((o) => o.y));
  let sxx = 0;
  let sxy = 0;
  let syy = 0;
  let sst = 0;
  for (const o of obs) {
    const g = grupos.get(o.x % p)!;
    sxx += (o.x - g.x) ** 2;
    sxy += (o.x - g.x) * (o.y - g.y);
    syy += (o.y - g.y) ** 2;
    sst += (o.y - mediaY) ** 2;
  }
  const pendiente = sxx > 0 ? sxy / sxx : 0;
  const sseRecta = Math.max(0, syy - pendiente * sxy);
  const glRecta = n - grupos.size - 1;

  const error = Math.sqrt(sseRecta / glRecta / sxx);
  const significativa =
    sxx > 0 &&
    glRecta > 0 &&
    Math.abs(pendiente) > CERO &&
    Math.abs(pendiente) > tStudent95(glRecta) * error;

  const sse = significativa ? sseRecta : syy;
  const gl = significativa ? glRecta : n - grupos.size;
  return {
    n,
    pendiente,
    significativa,
    r2: sst > CERO ? 1 - sse / sst : 0,
    mediaX,
    mediaY,
    grupos,
    periodo: p,
    sxx,
    s: Math.sqrt(sse / gl),
    gl,
  };
}

/** Altura de la recta de tendencia en x, sin el vaivén semanal. */
export function recta(r: Regresion, x: number): number {
  return r.mediaY + (r.significativa ? r.pendiente * (x - r.mediaX) : 0);
}

/** Estimación de un día, con su intervalo de predicción de 95 %. Nunca es negativa: son conteos. */
export function estimar(r: Regresion, x: number): Estimacion {
  return sumar(r, [x]);
}

/**
 * Estimación del total de varios días. El intervalo considera que el error de la recta y el del
 * nivel de cada día se repiten en todos los días sumados, no solo el ruido de cada uno.
 */
export function sumar(r: Regresion, xs: readonly number[]): Estimacion {
  let valor = 0;
  let palanca = 0;
  const veces = new Map<number, number>();
  for (const x of xs) {
    const k = x % r.periodo;
    const g = r.grupos.get(k) ?? { n: r.n, x: r.mediaX, y: r.mediaY };
    valor += Math.max(0, g.y + (r.significativa ? r.pendiente * (x - g.x) : 0));
    palanca += x - g.x;
    veces.set(k, (veces.get(k) ?? 0) + 1);
  }
  let varianza = xs.length;
  for (const [k, v] of veces) varianza += v ** 2 / (r.grupos.get(k)?.n ?? r.n);
  if (r.significativa) varianza += palanca ** 2 / r.sxx;
  const margen = tStudent95(r.gl) * r.s * Math.sqrt(varianza);
  return { valor, min: Math.max(0, valor - margen), max: valor + margen };
}

/** Cuantil 97.5 % de la t de Student (expansión de Cornish–Fisher; exacta para 1 y 2 grados). */
export function tStudent95(gl: number): number {
  if (gl <= 1) return 12.706;
  if (gl === 2) return 4.303;
  const z = 1.959964;
  return (
    z +
    (z ** 3 + z) / (4 * gl) +
    (5 * z ** 5 + 16 * z ** 3 + 3 * z) / (96 * gl ** 2) +
    (3 * z ** 7 + 19 * z ** 5 + 17 * z ** 3 - 15 * z) / (384 * gl ** 3)
  );
}

function media(v: readonly number[]): number {
  return v.reduce((a, b) => a + b, 0) / v.length;
}
