import { Component, computed, input } from '@angular/core';

import type { Renglon } from '../core/api/models';
import { cambio, enPalabras, exito } from './comparar';

/**
 * Desglose contra el periodo anterior: la barra es lo de ahora y la marca, lo de antes. La tabla es la
 * gráfica: cada número se lee sin el color.
 */
@Component({
  selector: 'app-comparativo',
  host: { class: 'block' },
  template: `
    <div class="overflow-x-auto">
      <table class="table">
        <caption class="sr-only">
          {{
            titulo()
          }}
        </caption>
        <thead class="text-base-content/80">
          <tr>
            <th scope="col">{{ columna() }}</th>
            <th scope="col" class="hidden w-2/5 min-w-32 sm:table-cell">
              <span class="flex items-center gap-x-3 font-normal">
                <span class="flex items-center gap-1.5"
                  ><span class="h-2 w-4 rounded-xs bg-primary"></span> Ahora</span
                >
                <span class="flex items-center gap-1.5"
                  ><span class="h-3.5 w-0.5 bg-secondary"></span> Antes</span
                >
              </span>
            </th>
            <th scope="col" class="text-right">Timbres</th>
            <th scope="col" class="text-right">Antes</th>
            <th scope="col" class="text-right">Con éxito</th>
          </tr>
        </thead>
        <tbody>
          @for (f of filas(); track f.clave) {
            <tr>
              <th scope="row" class="font-medium">{{ f.nombre }}</th>
              <td class="hidden sm:table-cell">
                <span class="relative block h-5" aria-hidden="true">
                  <span
                    class="absolute inset-y-1 left-0 rounded-r-sm bg-primary transition-[width] duration-500 motion-reduce:transition-none"
                    [style.width.%]="f.ahora"
                  ></span>
                  @if (f.antes > 0) {
                    <span
                      class="absolute inset-y-0 w-0.5 bg-secondary ring-1 ring-base-100 transition-[left] duration-500 motion-reduce:transition-none"
                      [style.left.%]="f.antes"
                    ></span>
                  }
                </span>
              </td>
              <td class="text-right font-semibold whitespace-nowrap tabular-nums">
                {{ f.timbrados }}
                <span class="block text-xs font-normal text-base-content/75">{{ f.cambio }}</span>
              </td>
              <td class="text-right tabular-nums">{{ f.timbradosAntes }}</td>
              <td class="text-right tabular-nums">{{ f.exito }}</td>
            </tr>
          } @empty {
            <tr>
              <td colspan="5" class="text-base-content/75">Sin solicitudes en el periodo.</td>
            </tr>
          }
        </tbody>
      </table>
    </div>
  `,
})
export class Comparativo {
  readonly titulo = input.required<string>();
  readonly columna = input.required<string>();
  readonly renglones = input.required<readonly Renglon[]>();
  /** Nombre de cada clave; sin él se muestra la clave. */
  readonly nombres = input<ReadonlyMap<string, string>>(new Map());

  protected readonly filas = computed(() => {
    const rs = this.renglones();
    const max = Math.max(1, ...rs.flatMap((r) => [r.actual.timbrados, r.anterior.timbrados]));
    return rs.map((r) => {
      const e = exito(r.actual);
      return {
        clave: r.clave,
        nombre: this.nombres().get(r.clave) ?? (r.clave || 'Sin identificar'),
        ahora: (r.actual.timbrados / max) * 100,
        // La marca mide 2 px: al 100 % se saldría de la celda
        antes: Math.min(99, (r.anterior.timbrados / max) * 100),
        timbrados: r.actual.timbrados.toLocaleString('es-MX'),
        timbradosAntes: r.anterior.timbrados.toLocaleString('es-MX'),
        cambio:
          enPalabras(cambio(r.actual.timbrados, r.anterior.timbrados)) ??
          (r.actual.timbrados ? 'nuevo' : ''),
        exito:
          e === null ? '—' : `${(e * 100).toLocaleString('es-MX', { maximumFractionDigits: 1 })} %`,
      };
    });
  });
}
