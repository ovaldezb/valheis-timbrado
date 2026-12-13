import { Component, input } from '@angular/core';

import type { Problem } from './error-reporter';

/** Mensaje de error accesible, con los campos rechazados y el id para soporte. */
@Component({
  selector: 'app-problem',
  host: { class: 'block' },
  template: `
    @if (problem(); as p) {
      <div class="alert alert-error items-start motion-safe:animate-aparece" role="alert">
        <i class="ri-error-warning-line text-xl" aria-hidden="true"></i>
        <div class="space-y-1">
          <p class="font-medium">{{ p.message }}</p>
          @if (p.fields.length) {
            <ul class="list-inside list-disc text-sm">
              @for (f of p.fields; track f.path) {
                <li>
                  <code>{{ f.path }}</code>: {{ f.reason }}
                  @if (f.expected) {
                    (esperado: {{ f.expected }})
                  }
                </li>
              }
            </ul>
          }
          @if (p.correlationId) {
            <p class="text-xs">
              Id de la solicitud: <code class="select-all">{{ p.correlationId }}</code>
            </p>
          }
        </div>
      </div>
    }
  `,
})
export class ProblemBox {
  readonly problem = input<Problem | null>(null);
}
