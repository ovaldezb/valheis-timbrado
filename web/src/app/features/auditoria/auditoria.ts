import { DatePipe, JsonPipe } from '@angular/common';
import { Component, inject, signal } from '@angular/core';
import { FormField, FormRoot, form } from '@angular/forms/signals';

import { AdminApi } from '../../core/api/admin-api';
import type { AuditQuery, AuditRecord } from '../../core/api/models';
import { ErrorReporter } from '../../shared/error-reporter';
import { Pager } from '../../shared/pager';
import { ProblemBox } from '../../shared/problem-box';

/** datetime-local (hora local) → ISO-8601 en UTC; vacío → undefined. */
export function toIso(local: string): string | undefined {
  if (!local) return undefined;
  const d = new Date(local);
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString();
}

@Component({
  selector: 'app-auditoria',
  imports: [DatePipe, JsonPipe, FormField, FormRoot, ProblemBox],
  template: `
    <h1>Auditoría</h1>
    <section class="card" aria-labelledby="filtros">
      <h2 id="filtros">Filtros</h2>
      <form [formRoot]="filtros" novalidate class="form-grid">
        <div>
          <label for="a-res">Recurso</label>
          <input id="a-res" placeholder="tenant/cliente-erp" [formField]="filtros.resource" />
        </div>
        <div>
          <label for="a-act">Acción</label>
          <input id="a-act" placeholder="token.issue" [formField]="filtros.action" />
        </div>
        <div>
          <label for="a-actor">Actor</label>
          <input
            id="a-actor"
            placeholder="console/… o arn:aws:sts::…"
            [formField]="filtros.actor"
          />
        </div>
        <div>
          <label for="a-from">Desde</label>
          <input id="a-from" type="datetime-local" [formField]="filtros.from" />
        </div>
        <div>
          <label for="a-to">Hasta</label>
          <input id="a-to" type="datetime-local" [formField]="filtros.to" />
        </div>
        <div class="align-end"><button type="submit" class="btn btn-primary">Buscar</button></div>
      </form>
    </section>
    <section class="card" aria-labelledby="registros">
      <h2 id="registros">Registros (del más reciente al más antiguo)</h2>
      <table>
        <caption class="visually-hidden">
          Registros de auditoría
        </caption>
        <thead>
          <tr>
            <th scope="col">Cuándo</th>
            <th scope="col">Actor</th>
            <th scope="col">Acción</th>
            <th scope="col">Recurso</th>
            <th scope="col">Resultado</th>
            <th scope="col">Detalle</th>
          </tr>
        </thead>
        <tbody>
          @for (r of pager.items(); track r.id) {
            <tr>
              <td>{{ r.at | date: 'medium' }}</td>
              <td class="wrap">
                <code>{{ r.actor }}</code>
              </td>
              <td>
                <code>{{ r.action }}</code>
              </td>
              <td class="wrap">{{ r.resource }}</td>
              <td>
                <span class="pill" [class.pill-off]="r.result !== 'ok'">{{ r.result }}</span>
              </td>
              <td>
                @if (r.before || r.after) {
                  <details>
                    <summary>Ver cambio</summary>
                    <p class="small">Antes</p>
                    <pre>{{ r.before | json }}</pre>
                    <p class="small">Después</p>
                    <pre>{{ r.after | json }}</pre>
                  </details>
                }
                <span class="muted small">{{ r.correlation_id }}</span>
              </td>
            </tr>
          } @empty {
            @if (!pager.loading()) {
              <tr>
                <td colspan="6" class="muted">Sin registros.</td>
              </tr>
            }
          }
        </tbody>
      </table>
      <app-problem [problem]="pager.problem()" />
      @if (pager.loading()) {
        <p aria-live="polite">Cargando…</p>
      }
      @if (pager.hasMore()) {
        <button type="button" class="btn btn-secondary" (click)="pager.more()">Cargar más</button>
      }
    </section>
  `,
})
export class Auditoria {
  private readonly api = inject(AdminApi);
  private query: AuditQuery = {};
  protected readonly pager = new Pager<AuditRecord>(
    (cursor) => this.api.listAudit({ ...this.query, cursor }),
    inject(ErrorReporter),
  );

  protected readonly filtros = form(
    signal({ resource: '', action: '', actor: '', from: '', to: '' }),
    {
      submission: {
        action: async (f) => {
          const v = f().value();
          this.query = {
            resource: v.resource.trim() || undefined,
            action: v.action.trim() || undefined,
            actor: v.actor.trim() || undefined,
            from: toIso(v.from),
            to: toIso(v.to),
          };
          await this.pager.reload();
          return undefined;
        },
      },
    },
  );

  constructor() {
    void this.pager.reload();
  }
}
