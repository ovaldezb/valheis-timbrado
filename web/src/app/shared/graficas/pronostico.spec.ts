import type { PuntoTendencia } from '../../core/api/models';
import { alcanceDelSaldo, cierreDelMes, desdeElInicio, modelo, rumbo, ultimos } from './pronostico';

const DIA_MS = 86_400_000;

/** `n` días completos que terminan el 11 de diciembre, más el 12 en curso con `hoy` timbres. */
export function serie(n: number, f: (x: number) => number, hoy: number | null): PuntoTendencia[] {
  const hoyMs = Date.parse('2026-12-12T06:00:00Z');
  const punto = (t: number, timbrados: number, completo: boolean): PuntoTendencia => ({
    inicio: new Date(t).toISOString(),
    solicitudes: timbrados,
    timbrados,
    fallos: 0,
    latencia_p95_ms: timbrados ? 900 : null,
    completo,
  });
  const ps = Array.from({ length: n }, (_, x) => punto(hoyMs - (n - x) * DIA_MS, f(x), true));
  return hoy === null ? ps : [...ps, punto(hoyMs, hoy, false)];
}

describe('pronóstico', () => {
  it('la serie empieza con la primera solicitud', () => {
    const ps = serie(10, (x) => (x < 4 ? 0 : 5), 0);
    expect(desdeElInicio(ps)).toHaveLength(7);
    expect(desdeElInicio(serie(5, () => 0, 0))).toEqual([]);
  });

  it('últimos: días completos más el que está en curso', () => {
    expect(
      ultimos(
        serie(40, () => 1, 1),
        28,
      ),
    ).toHaveLength(29);
    expect(
      ultimos(
        serie(10, () => 1, null),
        28,
      ),
    ).toHaveLength(10);
  });

  it('el modelo ignora el día en curso y los días sin dato', () => {
    const ps = serie(28, (x) => (x % 7 === 0 ? 0 : 10), 1);
    const m = modelo(ps, (p) => p.timbrados)!;
    expect(m.n).toBe(28);
    expect(rumbo(m)).toBe('estable');
    expect(modelo(ps, (p) => p.latencia_p95_ms)!.n).toBe(24);
    expect(
      rumbo(
        modelo(
          serie(28, (x) => 3 * x, 0),
          (p) => p.timbrados,
        )!,
      ),
    ).toBe('alza');
    expect(
      rumbo(
        modelo(
          serie(28, (x) => 90 - 3 * x, 0),
          (p) => p.timbrados,
        )!,
      ),
    ).toBe('baja');
  });

  it('cierre del mes: lo que va más lo que falta, sin contar hoy dos veces', () => {
    const todos = serie(28, () => 10, 4);
    const m = modelo(todos, (p) => p.timbrados)!;
    const c = cierreDelMes(todos, todos, m)!;
    expect(c.mes).toBe('diciembre de 2026');
    expect(c.llevan).toBe(11 * 10 + 4); // del 1 al 11, más hoy
    expect(c.estimado.valor).toBeCloseTo(310, 6); // 31 días de 10
    // Un día mejor que lo estimado no resta: el cierre nunca es menor que lo que va
    const pico = serie(28, () => 10, 500);
    expect(cierreDelMes(pico, pico, m)!.estimado.min).toBeGreaterThanOrEqual(610);
    expect(cierreDelMes([], [], m)).toBeNull();
  });

  it('alcance del saldo', () => {
    const ps = serie(28, () => 10, 4);
    const m = modelo(ps, (p) => p.timbrados)!;
    // Hoy faltan 6, luego 10 por día: 25 se acaban el 14
    const a = alcanceDelSaldo(25, ps, m)!;
    expect(a.dias).toBe(2);
    expect(a.fecha.toISOString()).toBe('2026-12-14T06:00:00.000Z');
    expect(alcanceDelSaldo(5000, ps, m)).toBeNull();
    expect(alcanceDelSaldo(5, [], m)).toBeNull();
  });
});
