import { Component, computed, input, signal } from '@angular/core';

import {
  anchoDelHost,
  cadaCuantas,
  etiquetaEje,
  etiquetaLarga,
  marcas,
  moverSeleccion,
} from './escala';
import { estimar, recta, type Estimacion, type Regresion } from './regresion';

export interface PuntoLinea {
  readonly inicio: string;
  /** null: sin dato ese día (no es cero). */
  readonly valor: number | null;
  /** Falso en el día en curso: se dibuja aparte y no entra en la tendencia. */
  readonly completo: boolean;
}

interface Posicion {
  readonly x: number;
  readonly inicio: string;
  readonly valor: number | null;
  readonly completo: boolean;
  readonly estimacion: Estimacion | null;
}

const DIA_MS = 86_400_000;
const M = { arriba: 12, derecha: 12, abajo: 26, izquierda: 48 };

/**
 * Línea por día con su recta de tendencia y la proyección con su intervalo de 95 % (spec 012). El
 * `modelo` viene ajustado con x = posición del punto en `puntos`.
 */
@Component({
  selector: 'app-grafica-linea',
  host: { class: 'block' },
  template: `
    <div
      class="relative rounded-field"
      tabindex="0"
      role="group"
      [attr.aria-label]="titulo() + '. Usa las flechas para recorrer los días.'"
      (keydown)="tecla($event)"
      (blur)="elegida.set(null)"
      (pointerdown)="apuntar($event)"
      (pointermove)="apuntar($event)"
      (pointerleave)="elegida.set(null)"
    >
      <svg
        class="block w-full select-none"
        [attr.viewBox]="'0 0 ' + ancho() + ' ' + alto()"
        [attr.height]="alto()"
        aria-hidden="true"
      >
        @for (t of ejeY(); track t.valor) {
          <line
            class="stroke-base-300"
            [attr.x1]="margen.izquierda"
            [attr.x2]="ancho() - margen.derecha"
            [attr.y1]="t.y"
            [attr.y2]="t.y"
          />
          <text
            class="fill-base-content/75 text-[11px] tabular-nums"
            text-anchor="end"
            dominant-baseline="middle"
            [attr.x]="margen.izquierda - 8"
            [attr.y]="t.y"
          >
            {{ formato()(t.valor) }}
          </text>
        }
        @for (t of ejeX(); track t.x) {
          <text
            class="fill-base-content/75 text-[11px]"
            text-anchor="middle"
            [attr.x]="t.px"
            [attr.y]="alto() - 6"
          >
            {{ t.texto }}
          </text>
        }

        <!-- Al cambiar el periodo el trazo se vuelve a revelar de izquierda a derecha -->
        @for (k of [clave()]; track k) {
          <g class="motion-safe:animate-revela">
            @if (trazos().banda; as d) {
              <path class="fill-neutral/10" [attr.d]="d" />
            }
            <path
              [class]="tono() === 'error' ? 'fill-error/10' : 'fill-primary/10'"
              [attr.d]="trazos().area"
            />
            @if (trazos().tendencia; as d) {
              <path
                class="fill-none stroke-neutral [stroke-dasharray:6_4] [stroke-width:1.5]"
                [attr.d]="d"
              />
            }
            <path
              class="fill-none [stroke-linecap:round] [stroke-linejoin:round] [stroke-width:2]"
              [class.stroke-primary]="tono() === 'primary'"
              [class.stroke-error]="tono() === 'error'"
              [attr.d]="trazos().linea"
            />
            @if (trazos().proyeccion; as d) {
              <path
                class="fill-none stroke-neutral [stroke-linecap:round] [stroke-linejoin:round] [stroke-width:1.5]"
                [attr.d]="d"
              />
            }
            @if (trazos().enCurso; as p) {
              <circle
                class="fill-base-100 [stroke-width:2]"
                [class.stroke-primary]="tono() === 'primary'"
                [class.stroke-error]="tono() === 'error'"
                r="4"
                [attr.cx]="p.px"
                [attr.cy]="p.py"
              />
            }
          </g>
        }

        @if (detalle(); as d) {
          <line
            class="stroke-neutral/60"
            [attr.x1]="d.px"
            [attr.x2]="d.px"
            [attr.y1]="margen.arriba"
            [attr.y2]="alto() - margen.abajo"
          />
          @if (d.py !== null) {
            <circle
              class="stroke-base-100 [stroke-width:2]"
              [class.fill-primary]="d.p.valor !== null && tono() === 'primary'"
              [class.fill-error]="d.p.valor !== null && tono() === 'error'"
              [class.fill-neutral]="d.p.valor === null"
              r="5"
              [attr.cx]="d.px"
              [attr.cy]="d.py"
            />
          }
        }
      </svg>

      <div aria-live="polite">
        @if (detalle(); as d) {
          <div
            class="pointer-events-none absolute top-2 z-10 min-w-40 rounded-box border border-base-300 bg-base-100 px-3 py-2 text-sm shadow-md"
            [style.left.px]="d.derecha ? d.px + 12 : null"
            [style.right.px]="d.derecha ? null : ancho() - d.px + 12"
          >
            <p class="text-xs text-base-content/75 first-letter:uppercase">{{ d.titulo }}</p>
            @if (d.p.valor !== null) {
              <p>
                <strong class="text-secondary">{{ formato()(d.p.valor) }}</strong>
                {{ unidad() }}
                @if (!d.p.completo) {
                  (en curso)
                }
              </p>
            } @else if (d.p.completo) {
              <p>Sin datos</p>
            }
            @if (d.p.estimacion; as e) {
              <p>
                <strong class="text-secondary">{{ formato()(e.valor) }}</strong> estimados
              </p>
              <p class="text-xs text-base-content/75">
                Entre {{ formato()(e.min) }} y {{ formato()(e.max) }}
              </p>
            }
          </div>
        }
      </div>
    </div>

    <div class="mt-2 flex flex-wrap items-center gap-x-5 gap-y-1 text-xs text-base-content/75">
      @if (modelo()) {
        <span class="flex items-center gap-2">
          <svg width="20" height="8" aria-hidden="true">
            <line
              x1="0"
              x2="20"
              y1="4"
              y2="4"
              class="[stroke-width:2]"
              [class.stroke-primary]="tono() === 'primary'"
              [class.stroke-error]="tono() === 'error'"
            />
          </svg>
          {{ leyenda() }}
        </span>
        <span class="flex items-center gap-2">
          <svg width="20" height="8" aria-hidden="true">
            <line
              x1="0"
              x2="20"
              y1="4"
              y2="4"
              class="stroke-neutral [stroke-dasharray:6_4] [stroke-width:1.5]"
            />
          </svg>
          {{ modelo()!.significativa ? 'Tendencia' : 'Promedio' }}
        </span>
        @if (proyectar() > 0) {
          <span class="flex items-center gap-2">
            <svg width="20" height="10" aria-hidden="true">
              <rect width="20" height="10" class="fill-neutral/10" />
              <line x1="0" x2="20" y1="5" y2="5" class="stroke-neutral [stroke-width:1.5]" />
            </svg>
            Proyección a {{ proyectar() }} días, con 95 % de confianza
          </span>
        }
      }
      <details class="basis-full">
        <summary class="w-fit cursor-pointer py-1 text-primary hover:underline">
          Ver como tabla
        </summary>
        <div class="table-box mt-2 max-h-72 overflow-y-auto">
          <table class="table table-xs">
            <caption class="sr-only">
              {{
                titulo()
              }}
            </caption>
            <thead>
              <tr>
                <th scope="col">Día</th>
                <th scope="col" class="text-right">{{ leyenda() }}</th>
                <th scope="col" class="text-right">Estimado</th>
                <th scope="col" class="text-right">Intervalo de 95 %</th>
              </tr>
            </thead>
            <tbody>
              @for (p of posiciones(); track p.x) {
                <tr>
                  <td class="first-letter:uppercase">{{ larga(p.inicio) }}</td>
                  <td class="text-right tabular-nums">
                    {{ p.valor === null ? '—' : formato()(p.valor) }}
                    @if (!p.completo && p.valor !== null) {
                      (en curso)
                    }
                  </td>
                  <td class="text-right tabular-nums">
                    {{ p.estimacion ? formato()(p.estimacion.valor) : '—' }}
                  </td>
                  <td class="text-right tabular-nums">
                    @if (p.estimacion; as e) {
                      {{ formato()(e.min) }} a {{ formato()(e.max) }}
                    } @else {
                      —
                    }
                  </td>
                </tr>
              }
            </tbody>
          </table>
        </div>
      </details>
    </div>
  `,
})
export class GraficaLinea {
  readonly titulo = input.required<string>();
  readonly leyenda = input.required<string>();
  readonly unidad = input('');
  readonly puntos = input.required<readonly PuntoLinea[]>();
  readonly modelo = input<Regresion | null>(null);
  /** Días que se proyectan después del último completo. */
  readonly proyectar = input(0);
  readonly tono = input<'primary' | 'error'>('primary');
  readonly alto = input(260);
  readonly formato = input<(n: number) => string>((n) => Math.round(n).toLocaleString('es-MX'));

  protected readonly margen = M;
  protected readonly ancho = anchoDelHost();
  protected readonly elegida = signal<number | null>(null);

  protected readonly clave = computed(
    () => `${this.puntos()[0]?.inicio ?? ''}/${this.puntos().length}`,
  );

  /** Días medidos y, si hay modelo, los proyectados. El día en curso lleva las dos cosas. */
  protected readonly posiciones = computed<Posicion[]>(() => {
    const ps = this.puntos();
    const m = this.modelo();
    const out: Posicion[] = ps.map((p, x) => ({
      ...p,
      x,
      estimacion: m && this.proyectar() > 0 && !p.completo ? estimar(m, x) : null,
    }));
    const completos = ps.filter((p) => p.completo).length;
    if (m && ps.length) {
      const base = Date.parse(ps[ps.length - 1].inicio);
      for (let x = ps.length; x < completos + this.proyectar(); x++) {
        const inicio = new Date(base + (x - ps.length + 1) * DIA_MS).toISOString();
        out.push({ x, inicio, valor: null, completo: false, estimacion: estimar(m, x) });
      }
    }
    return out;
  });

  private readonly ticks = computed(() => {
    let max = 0;
    for (const p of this.posiciones()) max = Math.max(max, p.valor ?? 0, p.estimacion?.max ?? 0);
    return marcas(max);
  });

  private px(x: number): number {
    const n = Math.max(1, this.posiciones().length - 1);
    return M.izquierda + (x / n) * (this.ancho() - M.izquierda - M.derecha);
  }
  private py(v: number): number {
    const t = this.ticks();
    const h = this.alto() - M.arriba - M.abajo;
    return M.arriba + h - (Math.max(0, v) / t[t.length - 1]) * h;
  }

  protected readonly ejeY = computed(() =>
    this.ticks().map((valor) => ({ valor, y: this.py(valor) })),
  );

  protected readonly ejeX = computed(() => {
    const ps = this.posiciones();
    const cada = cadaCuantas(ps.length, this.ancho() - M.izquierda - M.derecha, 'dia');
    return ps
      .filter((p) => p.x % cada === 0)
      .map((p) => ({ x: p.x, px: this.px(p.x), texto: etiquetaEje(p.inicio, 'dia') }))
      .filter((t) => t.px <= this.ancho() - 24);
  });

  protected readonly trazos = computed(() => {
    const ps = this.posiciones();
    const m = this.modelo();
    const xy = (x: number, v: number) => `${this.px(x).toFixed(1)},${this.py(v).toFixed(1)}`;

    // Un hueco (día sin dato) corta la línea en lugar de unir dos días que no son vecinos.
    const tramos: Posicion[][] = [];
    for (const p of ps) {
      if (!p.completo || p.valor === null) continue;
      const ultimo = tramos[tramos.length - 1];
      if (ultimo && ultimo[ultimo.length - 1].x === p.x - 1) ultimo.push(p);
      else tramos.push([p]);
    }
    const lineaDe = (t: Posicion[]) => 'M' + t.map((p) => xy(p.x, p.valor!)).join('L');
    const est = ps.filter((p) => p.estimacion);
    const curso = ps.find((p) => !p.completo && p.valor !== null);
    const ultimoMedido = ps.filter((p) => p.completo).length - 1;
    return {
      // Un punto aislado se dibuja como un trazo de longitud cero (punta redonda)
      linea: tramos.map((t) => lineaDe(t) + (t.length === 1 ? 'h0' : '')).join(''),
      area: tramos
        .map((t) => `${lineaDe(t)}L${xy(t[t.length - 1].x, 0)}L${xy(t[0].x, 0)}Z`)
        .join(''),
      tendencia:
        m && ultimoMedido > 0
          ? `M${xy(0, recta(m, 0))}L${xy(ultimoMedido, recta(m, ultimoMedido))}`
          : null,
      proyeccion: est.length ? 'M' + est.map((p) => xy(p.x, p.estimacion!.valor)).join('L') : null,
      banda: est.length
        ? 'M' +
          est.map((p) => xy(p.x, p.estimacion!.max)).join('L') +
          'L' +
          [...est]
            .reverse()
            .map((p) => xy(p.x, p.estimacion!.min))
            .join('L') +
          'Z'
        : null,
      enCurso: curso ? { px: this.px(curso.x), py: this.py(curso.valor!) } : null,
    };
  });

  protected readonly detalle = computed(() => {
    const i = this.elegida();
    const p = i === null ? undefined : this.posiciones()[i];
    if (!p) return null;
    const px = this.px(p.x);
    const v = p.valor ?? p.estimacion?.valor ?? null;
    return {
      p,
      px,
      py: v === null ? null : this.py(v),
      derecha: px < this.ancho() / 2,
      titulo: this.larga(p.inicio),
    };
  });

  protected larga(inicio: string): string {
    return etiquetaLarga(inicio, 'dia');
  }

  protected apuntar(e: PointerEvent): void {
    const caja = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const n = this.posiciones().length;
    const util = caja.width - M.izquierda - M.derecha;
    if (n === 0 || util <= 0) return;
    const i = Math.round(((e.clientX - caja.left - M.izquierda) / util) * (n - 1));
    this.elegida.set(Math.min(n - 1, Math.max(0, i)));
  }

  protected tecla(e: KeyboardEvent): void {
    const i = moverSeleccion(e.key, this.elegida(), this.posiciones().length);
    if (i !== this.elegida()) {
      e.preventDefault();
      this.elegida.set(i);
    }
  }
}
