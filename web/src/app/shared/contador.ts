import { Component, DestroyRef, effect, inject, input, signal, untracked } from '@angular/core';

const DURACION_MS = 700;

/**
 * Número que cuenta hasta su valor nuevo, para que se note qué cambió al actualizar. Con
 * prefers-reduced-motion (o sin soporte) cambia de golpe.
 */
@Component({
  selector: 'app-contador',
  template: `{{ texto() }}`,
})
export class Contador {
  readonly valor = input.required<number>();
  protected readonly texto = signal('');
  private mostrado = 0;
  private cuadro = 0;

  constructor() {
    effect(() => {
      const hasta = this.valor();
      untracked(() => this.animar(hasta));
    });
    inject(DestroyRef).onDestroy(() => cancelAnimationFrame(this.cuadro));
  }

  private animar(hasta: number): void {
    cancelAnimationFrame(this.cuadro);
    const desde = this.mostrado;
    if (
      desde === hasta ||
      !globalThis.matchMedia?.('(prefers-reduced-motion: no-preference)').matches
    ) {
      this.pintar(hasta);
      return;
    }
    const t0 = performance.now();
    const paso = (t: number) => {
      const p = Math.min(1, Math.max(0, (t - t0) / DURACION_MS));
      this.pintar(p === 1 ? hasta : Math.round(desde + (hasta - desde) * (1 - (1 - p) ** 3)));
      if (p < 1) this.cuadro = requestAnimationFrame(paso);
    };
    this.pintar(desde);
    this.cuadro = requestAnimationFrame(paso);
  }

  private pintar(n: number): void {
    this.mostrado = n;
    this.texto.set(n.toLocaleString('es-MX'));
  }
}
