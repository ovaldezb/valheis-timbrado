import { Component, input } from '@angular/core';

import type { Problem } from './error-reporter';

/** Mensaje de error accesible, con los campos rechazados y el id para soporte. */
@Component({
  selector: 'app-problem',
  template: `
    @if (problem(); as p) {
      <div class="alert alert-error" role="alert">
        <p>{{ p.message }}</p>
        @if (p.fields.length) {
          <ul>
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
          <p class="muted small">
            Id de la solicitud: <code>{{ p.correlationId }}</code>
          </p>
        }
      </div>
    }
  `,
})
export class ProblemBox {
  readonly problem = input<Problem | null>(null);
}
