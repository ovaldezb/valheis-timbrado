import { Component, computed, input } from '@angular/core';

export type TonoSello = 'primary' | 'success' | 'warning' | 'error' | 'neutral' | 'accent';

const CENTRO = 60;
const ANILLO = 55;
const VUELTA = 2 * Math.PI * ANILLO;

/**
 * Roseta de seguridad (guilloché), como la de billetes y documentos fiscales: ondas iguales giradas
 * alrededor de un círculo. Siempre es la misma, así que se calcula una vez.
 */
const ROSETA: readonly string[] = Array.from({ length: 8 }, (_, onda) => {
  const fase = (onda * 2 * Math.PI) / 8;
  let d = '';
  for (let i = 0; i <= 240; i++) {
    const a = (i / 240) * 2 * Math.PI;
    const r = 37 + 9 * Math.cos(9 * a + fase);
    d += `${i ? 'L' : 'M'}${(CENTRO + r * Math.cos(a)).toFixed(1)},${(CENTRO + r * Math.sin(a)).toFixed(1)}`;
  }
  return d + 'Z';
});

const TONOS: Record<TonoSello, string> = {
  primary: 'text-primary',
  success: 'text-success',
  warning: 'text-warning',
  error: 'text-error',
  neutral: 'text-neutral',
  accent: 'text-accent',
};

/**
 * El sello del portal (spec 013). El anillo dice cuánto lleva: en partes (`de`) para un proceso o
 * continuo para una vigencia. Es un dibujo: quien lo usa escribe al lado lo mismo con palabras.
 */
@Component({
  selector: 'app-sello',
  host: { class: 'relative inline-grid shrink-0 place-items-center', 'aria-hidden': 'true' },
  template: `
    @if (estampar()) {
      <span
        class="absolute inset-0 rounded-full border-2 border-current opacity-0 motion-safe:animate-onda {{
          tonos[tono()]
        }}"
      ></span>
    }
    <svg
      viewBox="0 0 120 120"
      class="size-full {{ tonos[tono()] }}"
      [class.motion-safe:animate-estampa]="estampar()"
    >
      @for (d of roseta; track $index) {
        <path
          class="fill-none stroke-current opacity-60 [stroke-dasharray:1] [stroke-width:0.6]"
          [class.motion-safe:animate-traza]="trazar()"
          [style.animation-delay.ms]="$index * 60"
          pathLength="1"
          [attr.d]="d"
        />
      }
      @for (s of arcos(); track $index) {
        <circle
          class="fill-none transition-[stroke-dasharray] duration-700 ease-out [stroke-width:4] motion-reduce:transition-none"
          [class]="s.lleno ? 'stroke-current' : 'stroke-current opacity-20'"
          cx="60"
          cy="60"
          r="55"
          [attr.stroke-dasharray]="s.trazo"
          [attr.transform]="'rotate(' + s.giro + ' 60 60)'"
        />
      }
      <circle class="fill-base-100" cx="60" cy="60" r="24" />
      <circle class="fill-none stroke-current [stroke-width:1.5]" cx="60" cy="60" r="24" />
    </svg>
    <i
      class="absolute {{ icono() }} {{ tonos[tono()] }}"
      [class.motion-safe:animate-estampa]="estampar()"
    ></i>
  `,
})
export class Sello {
  readonly icono = input('ri-shield-check-fill');
  readonly tono = input<TonoSello>('primary');
  /** De 0 a 1 sin `de`; con `de`, cuántas partes van. */
  readonly avance = input(1);
  readonly de = input(0);
  /** Cae como un sello de goma: solo cuando algo acaba de quedar aceptado. */
  readonly estampar = input(false);
  /** La roseta se dibuja al aparecer. */
  readonly trazar = input(false);

  protected readonly roseta = ROSETA;
  protected readonly tonos = TONOS;

  protected readonly arcos = computed(() => {
    const n = this.de();
    if (!n) {
      const lleno = Math.min(1, Math.max(0, this.avance())) * VUELTA;
      return [
        { giro: -90, lleno: false, trazo: `${VUELTA} 0` },
        { giro: -90, lleno: true, trazo: `${lleno} ${VUELTA}` },
      ];
    }
    const largo = VUELTA / n - 5;
    return Array.from({ length: n }, (_, i) => ({
      giro: -90 + (i * 360) / n,
      lleno: i < this.avance(),
      trazo: `${largo} ${VUELTA}`,
    }));
  });
}
