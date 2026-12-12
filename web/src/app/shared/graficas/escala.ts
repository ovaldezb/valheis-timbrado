import {
  DestroyRef,
  ElementRef,
  afterNextRender,
  inject,
  signal,
  type Signal,
} from '@angular/core';

const ZONA = 'America/Mexico_City';
const DIA = new Intl.DateTimeFormat('es-MX', { timeZone: ZONA, day: 'numeric', month: 'short' });
const DIA_LARGO = new Intl.DateTimeFormat('es-MX', {
  timeZone: ZONA,
  weekday: 'long',
  day: 'numeric',
  month: 'long',
});
const HORA = new Intl.DateTimeFormat('es-MX', {
  timeZone: ZONA,
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
});

export type Granularidad = 'dia' | 'hora';

/** Etiqueta del eje: "12 dic" o "14:00", en la hora de la Ciudad de México. */
export function etiquetaEje(inicio: string, por: Granularidad): string {
  const d = new Date(inicio);
  return por === 'hora' ? HORA.format(d) : DIA.format(d);
}

/** Etiqueta completa para el detalle y la tabla: "viernes, 12 de diciembre" con la hora si aplica. */
export function etiquetaLarga(inicio: string, por: Granularidad): string {
  const d = new Date(inicio);
  return por === 'hora' ? `${DIA.format(d)}, ${HORA.format(d)}` : DIA_LARGO.format(d);
}

/** Marcas redondas (1, 2 o 5 × 10ⁿ) de 0 a por lo menos `max`. */
export function marcas(max: number, cuantas = 4): number[] {
  if (!(max > 0)) return [0, 1];
  const bruto = max / cuantas;
  const potencia = 10 ** Math.floor(Math.log10(bruto));
  const paso = Math.max(
    1,
    ([1, 2, 5, 10].find((m) => m * potencia >= bruto - 1e-9) ?? 10) * potencia,
  );
  const out = [0];
  while (out[out.length - 1] < max) out.push(out[out.length - 1] + paso);
  return out;
}

/**
 * Cada cuántas posiciones va una etiqueta del eje X para que no se encimen. Los días van por
 * semanas, para que siempre caiga el mismo día.
 */
export function cadaCuantas(n: number, ancho: number, por: Granularidad): number {
  const caben = Math.max(1, Math.floor(ancho / 64));
  const pasos = por === 'dia' ? [1, 7, 14, 28, 56] : [1, 2, 3, 6, 12, 24, 48];
  return pasos.find((p) => n / p <= caben) ?? pasos[pasos.length - 1];
}

/** Ancho del componente en píxeles, para dibujar el SVG a escala 1:1 (texto y trazos nítidos). */
export function anchoDelHost(inicial = 640): Signal<number> {
  const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  const destroy = inject(DestroyRef);
  const ancho = signal(inicial);
  afterNextRender(() => {
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(([e]) => {
      const w = Math.round(e.contentRect.width);
      if (w > 0) ancho.set(w);
    });
    ro.observe(host);
    destroy.onDestroy(() => ro.disconnect());
  });
  return ancho;
}

/** Posición elegida con el puntero o las flechas; null si no hay. */
export function moverSeleccion(tecla: string, actual: number | null, n: number): number | null {
  switch (tecla) {
    case 'ArrowRight':
      return actual === null ? 0 : Math.min(n - 1, actual + 1);
    case 'ArrowLeft':
      return actual === null ? n - 1 : Math.max(0, actual - 1);
    case 'Home':
      return 0;
    case 'End':
      return n - 1;
    case 'Escape':
      return null;
  }
  return actual;
}
