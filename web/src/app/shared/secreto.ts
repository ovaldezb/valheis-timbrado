import { Component, computed, input, signal } from '@angular/core';

/** Un valor secreto: tapado hasta que la persona lo pide. Se puede copiar sin mostrarlo. */
@Component({
  selector: 'app-secreto',
  host: { class: 'block' },
  template: `
    <code
      class="secret block rounded-field border border-base-300 bg-base-100 p-3 break-all text-base-content"
      [class.select-all]="visible()"
      >{{ visible() ? valor() : tapado() }}</code
    >
    <div class="mt-3 flex flex-wrap items-center gap-2">
      <button type="button" class="btn btn-secondary btn-sm" (click)="copiar()">
        @if (copiado()) {
          <i class="ri-check-line motion-safe:animate-estampa" aria-hidden="true"></i> Copiado
        } @else {
          <i class="ri-file-copy-line" aria-hidden="true"></i> Copiar
        }
      </button>
      <button
        type="button"
        class="btn btn-ghost btn-sm"
        [attr.aria-pressed]="visible()"
        (click)="visible.set(!visible())"
      >
        <i [class]="visible() ? 'ri-eye-off-line' : 'ri-eye-line'" aria-hidden="true"></i>
        {{ visible() ? 'Ocultar' : 'Mostrar' }}
      </button>
      <ng-content />
      <span class="sr-only" role="status">{{ copiado() ? 'Copiado al portapapeles' : '' }}</span>
    </div>
  `,
})
export class Secreto {
  readonly valor = input.required<string>();
  protected readonly visible = signal(false);
  protected readonly copiado = signal(false);
  protected readonly tapado = computed(() => '•'.repeat(28) + this.valor().slice(-4));

  protected async copiar(): Promise<void> {
    await navigator.clipboard.writeText(this.valor());
    this.copiado.set(true);
  }
}
