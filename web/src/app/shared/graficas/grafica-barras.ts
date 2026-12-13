import { Component, computed, input, signal } from '@angular/core';

import type { PuntoTendencia } from '../../core/api/models';
import {
  anchoDelHost,
  cadaCuantas,
  etiquetaEje,
  etiquetaLarga,
  marcas,
  moverSeleccion,
  type Granularidad,
} from './escala';

const M = { arriba: 12, derecha: 8, abajo: 26, izquierda: 48 };
const MAX_BARRA = 24;

/** Timbrados y fallos por hora o por día, apilados (spec 012). */
@Component({
  selector: 'app-grafica-barras',
  host: { class: 'block' },
  template: `
    <div
      class="relative rounded-field"
      tabindex="0"
      role="group"
      [attr.aria-label]="titulo() + '. Usa las flechas para recorrer las barras.'"
      (keydown)="tecla($event)"
      (blur)="elegida.set(null)"
      (pointerdown)="apuntar($event)"
      (pointermove)="apuntar($event)"
      (pointerleave)="elegida.set(null)"
    >
      <svg
        class="block w-full select-none"
        [attr.viewBox]="'0 0 ' + ancho() + ' ' + alto"
        [attr.height]="alto"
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
            {{ numero(t.valor) }}
          </text>
        }
        @for (b of barras(); track b.p.inicio) {
          <g
            class="origin-bottom transition-opacity [transform-box:fill-box] motion-safe:animate-crece"
            [class.opacity-50]="elegida() !== null && elegida() !== b.i"
            [style.animation-delay.ms]="b.retraso"
          >
            <path class="fill-primary" [attr.d]="b.timbrados" />
            <path class="fill-error" [attr.d]="b.fallos" />
          </g>
          @if (b.texto) {
            <text
              class="fill-base-content/75 text-[11px]"
              text-anchor="middle"
              [attr.x]="b.centro"
              [attr.y]="alto - 6"
            >
              {{ b.texto }}
            </text>
          }
        }
      </svg>
      <div aria-live="polite">
        @if (detalle(); as d) {
          <div
            class="pointer-events-none absolute top-2 z-10 min-w-40 rounded-box border border-base-300 bg-base-100 px-3 py-2 text-sm shadow-md"
            [style.left.px]="d.derecha ? d.centro + 20 : null"
            [style.right.px]="d.derecha ? null : ancho() - d.centro + 20"
          >
            <p class="text-xs text-base-content/75 first-letter:uppercase">
              {{ larga(d.p.inicio) }}
              @if (!d.p.completo) {
                (en curso)
              }
            </p>
            <p class="flex items-center gap-2">
              <span class="h-0.5 w-3 bg-primary"></span>
              <strong class="text-secondary">{{ numero(d.p.timbrados) }}</strong> timbrados
            </p>
            <p class="flex items-center gap-2">
              <span class="h-0.5 w-3 bg-error"></span>
              <strong class="text-secondary">{{ numero(d.p.fallos) }}</strong> fallos
            </p>
          </div>
        }
      </div>
    </div>

    <div class="mt-2 flex flex-wrap items-center gap-x-5 gap-y-1 text-xs text-base-content/75">
      <span class="flex items-center gap-2"
        ><span class="size-3 rounded-xs bg-primary"></span> Timbrados</span
      >
      <span class="flex items-center gap-2"
        ><span class="size-3 rounded-xs bg-error"></span> Fallos</span
      >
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
                <th scope="col">{{ por() === 'hora' ? 'Hora' : 'Día' }}</th>
                <th scope="col" class="text-right">Timbrados</th>
                <th scope="col" class="text-right">Fallos</th>
              </tr>
            </thead>
            <tbody>
              @for (p of puntos(); track p.inicio) {
                <tr>
                  <td class="first-letter:uppercase">{{ larga(p.inicio) }}</td>
                  <td class="text-right tabular-nums">{{ numero(p.timbrados) }}</td>
                  <td class="text-right tabular-nums">{{ numero(p.fallos) }}</td>
                </tr>
              }
            </tbody>
          </table>
        </div>
      </details>
    </div>
  `,
})
export class GraficaBarras {
  readonly titulo = input.required<string>();
  readonly puntos = input.required<readonly PuntoTendencia[]>();
  readonly por = input.required<Granularidad>();

  protected readonly alto = 220;
  protected readonly margen = M;
  protected readonly ancho = anchoDelHost();
  protected readonly elegida = signal<number | null>(null);

  private readonly ticks = computed(() =>
    marcas(Math.max(0, ...this.puntos().map((p) => p.timbrados + p.fallos))),
  );
  private y(v: number): number {
    const t = this.ticks();
    const h = this.alto - M.arriba - M.abajo;
    return M.arriba + h - (v / t[t.length - 1]) * h;
  }
  protected readonly ejeY = computed(() =>
    this.ticks().map((valor) => ({ valor, y: this.y(valor) })),
  );

  protected readonly barras = computed(() => {
    const ps = this.puntos();
    const util = this.ancho() - M.izquierda - M.derecha;
    const banda = util / Math.max(1, ps.length);
    const w = Math.min(MAX_BARRA, Math.max(2, banda - 4));
    const cada = cadaCuantas(ps.length, util, this.por());
    return ps.map((p, i) => {
      const centro = M.izquierda + banda * (i + 0.5);
      const x = centro - w / 2;
      const base = this.y(0);
      const corte = this.y(p.timbrados);
      const tope = this.y(p.timbrados + p.fallos);
      // 2 px de aire entre los dos tramos; solo el de arriba lleva esquinas redondas
      const aire = p.timbrados > 0 && p.fallos > 0 ? 2 : 0;
      return {
        p,
        i,
        centro,
        retraso: Math.round((i / ps.length) * 300),
        timbrados: rect(x, w, corte, base, p.fallos === 0),
        fallos: rect(x, w, Math.min(tope, corte - aire - 1), corte - aire, true, p.fallos === 0),
        texto: i % cada === 0 ? etiquetaEje(p.inicio, this.por()) : '',
      };
    });
  });

  protected readonly detalle = computed(() => {
    const i = this.elegida();
    const b = i === null ? undefined : this.barras()[i];
    return b ? { ...b, derecha: b.centro < this.ancho() / 2 } : null;
  });

  protected numero(n: number): string {
    return n.toLocaleString('es-MX');
  }
  protected larga(inicio: string): string {
    return etiquetaLarga(inicio, this.por());
  }

  protected apuntar(e: PointerEvent): void {
    const caja = (e.currentTarget as HTMLElement).getBoundingClientRect();
    const n = this.puntos().length;
    const util = caja.width - M.izquierda - M.derecha;
    if (n === 0 || util <= 0) return;
    const i = Math.floor(((e.clientX - caja.left - M.izquierda) / util) * n);
    this.elegida.set(Math.min(n - 1, Math.max(0, i)));
  }

  protected tecla(e: KeyboardEvent): void {
    const i = moverSeleccion(e.key, this.elegida(), this.puntos().length);
    if (i !== this.elegida()) {
      e.preventDefault();
      this.elegida.set(i);
    }
  }
}

/** Barra de `arriba` a `abajo`; las esquinas de arriba se redondean 4 px si es la punta. */
function rect(x: number, w: number, arriba: number, abajo: number, punta: boolean, vacia = false) {
  const h = abajo - arriba;
  if (vacia || h <= 0) return '';
  const r = punta ? Math.min(4, h, w / 2) : 0;
  return `M${x},${abajo}V${arriba + r}q0,${-r} ${r},${-r}H${x + w - r}q${r},0 ${r},${r}V${abajo}Z`;
}
