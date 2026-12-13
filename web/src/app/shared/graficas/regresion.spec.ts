import { ajustar, estimar, recta, sumar, tStudent95 } from './regresion';

const serie = (n: number, f: (x: number) => number) =>
  Array.from({ length: n }, (_, x) => ({ x, y: f(x) }));
/** Ruido determinista de media casi cero. */
const ruido = (x: number) => ((x * 7919) % 13) - 6;
const SEMANA = [110, 120, 125, 118, 105, 20, 8];

describe('regresión', () => {
  it('coincide con un caso de referencia calculado a mano', () => {
    // y = 1,3,2,5,4,6,8: Sxx = 28, Sxy = 29, Syy = 34.857
    const r = ajustar(
      [1, 3, 2, 5, 4, 6, 8].map((y, x) => ({ x, y })),
      1,
    )!;
    expect(r.pendiente).toBeCloseTo(29 / 28, 10);
    expect(r.mediaY).toBeCloseTo(29 / 7, 10);
    const syy = 155 - 29 ** 2 / 7;
    expect(r.r2).toBeCloseTo(29 ** 2 / 28 / syy, 10);
    expect(r.s).toBeCloseTo(Math.sqrt((syy - 29 ** 2 / 28) / 5), 10);
    expect(r.significativa).toBe(true);
    // Intervalo de predicción clásico en x = 7: s·t·√(1 + 1/n + (x−x̄)²/Sxx)
    const e = estimar(r, 7);
    expect(e.valor).toBeCloseTo(29 / 7 + (29 / 28) * 4, 10);
    expect(e.max - e.valor).toBeCloseTo(tStudent95(5) * r.s * Math.sqrt(1 + 1 / 7 + 16 / 28), 10);
  });

  it('el ritmo semanal no esconde la tendencia', () => {
    const datos = serie(28, (x) => SEMANA[x % 7] + 0.8 * x + ruido(x) / 3);
    expect(ajustar(datos, 1)!.significativa).toBe(false);
    const r = ajustar(datos)!;
    expect(r.significativa).toBe(true);
    expect(r.pendiente).toBeGreaterThan(0.6);
    expect(r.pendiente).toBeLessThan(1);
    expect(r.r2).toBeGreaterThan(0.95);
    // La proyección respeta el día: el domingo estima mucho menos que el martes
    expect(estimar(r, 29).valor).toBeGreaterThan(estimar(r, 34).valor + 80);
  });

  it('sin tendencia clara proyecta el nivel', () => {
    const r = ajustar(
      serie(28, (x) => 50 + ruido(x)),
      1,
    )!;
    expect(r.significativa).toBe(false);
    expect(recta(r, 100)).toBe(r.mediaY);
    expect(estimar(r, 100).valor).toBeCloseTo(r.mediaY, 10);
  });

  it('serie constante y recta perfecta', () => {
    const c = ajustar(serie(10, () => 5))!;
    expect(c.significativa).toBe(false);
    expect(c.r2).toBe(0);
    expect(estimar(c, 20)).toEqual({ valor: 5, min: 5, max: 5 });
    const l = ajustar(serie(10, (x) => 2 * x))!;
    expect(l.significativa).toBe(true);
    expect(estimar(l, 10).valor).toBeCloseTo(20, 10);
  });

  it('pocos datos: no afirma nada; huecos: sí ajusta', () => {
    expect(ajustar(serie(6, (x) => x))).toBeNull();
    const r = ajustar(
      serie(28, (x) => x).filter((o) => o.x % 5 !== 0),
      1,
    )!;
    expect(r.pendiente).toBeCloseTo(1, 10);
  });

  it('nunca estima negativos y la suma es más precisa que sumar los márgenes', () => {
    const baja = ajustar(
      serie(28, (x) => Math.max(0, 30 - x + ruido(x) / 6)),
      1,
    )!;
    expect(estimar(baja, 60)).toMatchObject({ valor: 0, min: 0 });
    const r = ajustar(serie(28, (x) => SEMANA[x % 7] + ruido(x)))!;
    const dias = [28, 29, 30, 31, 32];
    const total = sumar(r, dias);
    const partes = dias.map((d) => estimar(r, d));
    expect(total.valor).toBeCloseTo(
      partes.reduce((a, p) => a + p.valor, 0),
      8,
    );
    expect(total.max - total.valor).toBeLessThan(partes.reduce((a, p) => a + p.max - p.valor, 0));
  });

  it('cuantiles de la t de Student de tabla', () => {
    for (const [gl, t] of [
      [1, 12.706],
      [2, 4.303],
      [5, 2.571],
      [10, 2.228],
      [20, 2.086],
      [75, 1.992],
    ]) {
      expect(Math.abs(tStudent95(gl) - t)).toBeLessThan(0.01);
    }
  });
});
