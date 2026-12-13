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
    <header class="mb-8 motion-safe:animate-entrada">
      <h1 class="page-title">
        <i class="ri-shield-check-line text-primary" aria-hidden="true"></i> Auditoría
      </h1>
      <p class="mt-1 text-base-content/75">Quién cambió qué, cuándo y desde dónde.</p>
    </header>
    <section
      class="card mb-6 border border-base-300 bg-base-100 shadow-sm motion-safe:animate-entrada"
      aria-labelledby="filtros"
    >
      <div class="card-body">
        <h2 class="section-title" id="filtros">
          <i class="ri-filter-3-line text-primary" aria-hidden="true"></i> Filtros
        </h2>
        <form [formRoot]="filtros" novalidate class="grid grid-cols-1 gap-4 md:grid-cols-2">
          <div>
            <label class="field-label" for="a-res">Recurso</label>
            <input
              class="input w-full"
              id="a-res"
              placeholder="tenant/cliente-erp"
              [formField]="filtros.resource"
            />
          </div>
          <div>
            <label class="field-label" for="a-act">Acción</label>
            <input
              class="input w-full"
              id="a-act"
              placeholder="token.issue"
              [formField]="filtros.action"
            />
          </div>
          <div>
            <label class="field-label" for="a-actor">Actor</label>
            <input
              class="input w-full"
              id="a-actor"
              placeholder="console/… o arn:aws:sts::…"
              [formField]="filtros.actor"
            />
          </div>
          <div>
            <label class="field-label" for="a-from">Desde</label>
            <input
              class="input w-full"
              id="a-from"
              type="datetime-local"
              [formField]="filtros.from"
            />
          </div>
          <div>
            <label class="field-label" for="a-to">Hasta</label>
            <input class="input w-full" id="a-to" type="datetime-local" [formField]="filtros.to" />
          </div>
          <div class="self-end"><button type="submit" class="btn btn-primary">Buscar</button></div>
        </form>
      </div>
    </section>
    <section
      class="card mb-6 border border-base-300 bg-base-100 shadow-sm motion-safe:animate-entrada"
      aria-labelledby="registros"
    >
      <div class="card-body">
        <h2 class="section-title" id="registros">
          <i class="ri-history-line text-primary" aria-hidden="true"></i> Registros (del más
          reciente al más antiguo)
        </h2>
        <div class="table-box">
          <table class="table">
            <caption class="sr-only">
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
                  <td class="break-words whitespace-normal">
                    <code>{{ r.actor }}</code>
                  </td>
                  <td>
                    <code>{{ r.action }}</code>
                  </td>
                  <td class="break-words whitespace-normal">{{ r.resource }}</td>
                  <td>
                    <span
                      class="badge badge-sm"
                      [class.badge-neutral]="r.result !== 'ok'"
                      [class.badge-success]="!(r.result !== 'ok')"
                      >{{ r.result }}</span
                    >
                  </td>
                  <td>
                    @if (r.before || r.after) {
                      <details class="collapse-arrow collapse rounded-box border border-base-300">
                        <summary class="collapse-title text-sm font-medium">Ver cambio</summary>
                        <p class="text-sm">Antes</p>
                        <pre class="max-h-64 overflow-auto rounded-field bg-base-200 p-3 text-xs">{{
                          r.before | json
                        }}</pre>
                        <p class="text-sm">Después</p>
                        <pre class="max-h-64 overflow-auto rounded-field bg-base-200 p-3 text-xs">{{
                          r.after | json
                        }}</pre>
                      </details>
                    }
                    <span class="text-xs text-base-content/70">{{ r.correlation_id }}</span>
                  </td>
                </tr>
              } @empty {
                @if (!pager.loading()) {
                  <tr>
                    <td colspan="6" class="text-base-content/75">Sin registros.</td>
                  </tr>
                }
              }
            </tbody>
          </table>
        </div>
        <app-problem [problem]="pager.problem()" />
        @if (pager.loading()) {
          <div class="space-y-2" aria-live="polite">
            <span class="sr-only">Cargando…</span>
            <div class="skeleton h-8 w-full"></div>
            <div class="skeleton h-8 w-full"></div>
          </div>
        }
        @if (pager.hasMore()) {
          <button type="button" class="btn btn-outline btn-primary btn-sm" (click)="pager.more()">
            Cargar más
          </button>
        }
      </div>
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
