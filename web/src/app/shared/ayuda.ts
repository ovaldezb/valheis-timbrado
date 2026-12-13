import { Component, type ElementRef, input, signal, viewChild } from '@angular/core';

let siguiente = 0;
const MARGEN = 12;

/**
 * Explica un término al pasar el cursor, al enfocar o al tocar. Se abre en la capa superior del
 * navegador: ninguna tabla ni tarjeta la recorta. Escape la cierra sin mover el foco (WCAG 1.4.13).
 */
@Component({
  selector: 'app-ayuda',
  host: {
    class: 'inline-flex align-middle',
    '(mouseenter)': 'abrir()',
    '(mouseleave)': 'cerrar()',
    '(keydown.escape)': 'cerrar()',
  },
  template: `
    <button
      #boton
      type="button"
      class="grid size-6 cursor-help place-items-center rounded-full text-primary transition-colors hover:bg-primary hover:text-primary-content focus-visible:bg-primary focus-visible:text-primary-content"
      [attr.aria-label]="'Qué significa ' + termino()"
      [attr.aria-describedby]="id"
      (focus)="abrir()"
      (blur)="cerrar()"
      (click)="abrir()"
    >
      <i class="ri-question-line" aria-hidden="true"></i>
    </button>
    <span
      #globo
      role="tooltip"
      popover="manual"
      class="pointer-events-none inset-auto m-0 w-72 max-w-[calc(100vw-1.5rem)] rounded-box border-0 bg-secondary px-4 py-3 text-left text-sm leading-relaxed font-normal text-secondary-content shadow-lg motion-safe:animate-aparece"
      [id]="id"
      [style.left.px]="lugar().x"
      [style.top.px]="lugar().y"
      ><ng-content
    /></span>
  `,
})
export class Ayuda {
  readonly termino = input.required<string>();

  protected readonly id = `ayuda-${siguiente++}`;
  protected readonly lugar = signal({ x: 0, y: 0 });
  private readonly boton = viewChild.required<ElementRef<HTMLElement>>('boton');
  private readonly globo = viewChild.required<ElementRef<HTMLElement>>('globo');

  protected abrir(): void {
    const g = this.globo().nativeElement;
    g.showPopover?.();
    // Ya visible se puede medir: centrada abajo del botón, o arriba si no cabe
    const b = this.boton().nativeElement.getBoundingClientRect();
    const x = b.left + b.width / 2 - g.offsetWidth / 2;
    const abajo = b.bottom + 6;
    this.lugar.set({
      x: Math.max(MARGEN, Math.min(x, window.innerWidth - g.offsetWidth - MARGEN)),
      y:
        abajo + g.offsetHeight > window.innerHeight
          ? Math.max(MARGEN, b.top - g.offsetHeight - 6)
          : abajo,
    });
  }

  protected cerrar(): void {
    this.globo().nativeElement.hidePopover?.();
  }
}
