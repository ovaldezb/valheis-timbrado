import { DatePipe } from '@angular/common';
import { Component, inject, input, resource, signal } from '@angular/core';
import { FormField, FormRoot, form, pattern, required } from '@angular/forms/signals';

import { AdminApi } from '../../core/api/admin-api';
import { mesActual, porcentaje, precio } from '../../shared/control';
import { ErrorReporter, type Problem } from '../../shared/error-reporter';
import { ProblemBox } from '../../shared/problem-box';

/** Tarifas por timbre del tenant, versionadas por mes (spec 007). */
@Component({
  selector: 'app-tenant-tarifas',
  imports: [DatePipe, FormField, FormRoot, ProblemBox],
  template: `
    <section
      id="tarifas"
      class="card mt-6 scroll-mt-24 border border-base-300 bg-base-100 shadow-sm motion-safe:animate-entrada"
      aria-labelledby="tarifas-titulo"
    >
      <div class="card-body">
        <h2 id="tarifas-titulo" class="section-title">
          <i class="ri-price-tag-3-line text-primary" aria-hidden="true"></i> Tarifa por timbre
        </h2>
        <p class="text-sm text-base-content/75">
          Cada tarifa aplica desde su mes hasta que otra la reemplace. Los meses cerrados ya no
          cambian.
        </p>
        <div class="table-box">
          <table class="table table-sm">
            <caption class="sr-only">
              Historial de tarifas
            </caption>
            <thead>
              <tr>
                <th scope="col">Desde</th>
                <th scope="col">Precio</th>
                <th scope="col">IVA</th>
                <th scope="col">Quién</th>
                <th scope="col">Cuándo</th>
              </tr>
            </thead>
            <tbody>
              @if (tarifas.hasValue()) {
                @for (t of tarifas.value().items; track t.vigente_desde; let first = $first) {
                  <tr [class.font-semibold]="first">
                    <td>{{ t.vigente_desde }}</td>
                    <td>{{ precio(t.precio_unitario) }}</td>
                    <td>{{ porcentaje(t.iva_tasa) }}</td>
                    <td class="break-all text-xs">
                      <code>{{ t.actor }}</code>
                    </td>
                    <td class="text-xs">{{ t.created_at | date: 'short' }}</td>
                  </tr>
                } @empty {
                  <tr>
                    <td colspan="5">
                      <span class="badge badge-warning gap-1"
                        ><i class="ri-alert-line" aria-hidden="true"></i> Sin tarifa</span
                      >
                      Sus timbres salen en el estado de cuenta en $0.00.
                    </td>
                  </tr>
                }
              }
            </tbody>
          </table>
        </div>
        <app-problem [problem]="loadProblem()" />
        <form
          [formRoot]="alta"
          novalidate
          class="grid grid-cols-1 items-start gap-4 md:grid-cols-4"
        >
          <div>
            <label class="field-label" for="tf-desde">Desde el mes</label>
            <input
              class="input w-full"
              id="tf-desde"
              type="month"
              [formField]="alta.vigente_desde"
            />
            @for (e of alta.vigente_desde().errors(); track e.kind) {
              <p class="field-error">{{ e.message }}</p>
            }
          </div>
          <div>
            <label class="field-label" for="tf-precio">Precio por timbre (MXN)</label>
            <input
              class="input w-full"
              id="tf-precio"
              inputmode="decimal"
              placeholder="1.20"
              [formField]="alta.precio_unitario"
            />
            @if (alta.precio_unitario().touched()) {
              @for (e of alta.precio_unitario().errors(); track e.kind) {
                <p class="field-error">{{ e.message }}</p>
              }
            }
          </div>
          <div>
            <label class="field-label" for="tf-iva">Tasa de IVA</label>
            <input
              class="input w-full"
              id="tf-iva"
              inputmode="decimal"
              [formField]="alta.iva_tasa"
            />
            @for (e of alta.iva_tasa().errors(); track e.kind) {
              <p class="field-error">{{ e.message }}</p>
            }
          </div>
          <div class="md:pt-7">
            <button type="submit" class="btn btn-primary" [disabled]="busy()">
              <i class="ri-save-3-line" aria-hidden="true"></i> Guardar tarifa
            </button>
          </div>
        </form>
        <app-problem [problem]="problem()" />
        @if (saved()) {
          <div class="alert alert-success motion-safe:animate-aparece" role="status">
            <i class="ri-checkbox-circle-line" aria-hidden="true"></i> Tarifa guardada.
          </div>
        }
      </div>
    </section>
  `,
})
export class TenantTarifas {
  readonly tenantId = input.required<string>();

  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);
  protected readonly precio = precio;
  protected readonly porcentaje = porcentaje;

  protected readonly tarifas = resource({
    params: () => this.tenantId(),
    loader: ({ params }) => this.api.listTarifas(params),
  });
  protected readonly loadProblem = this.errors.watch(this.tarifas.error);
  protected readonly busy = signal(false);
  protected readonly saved = signal(false);
  protected readonly problem = signal<Problem | null>(null);

  protected readonly alta = form(
    signal({ vigente_desde: mesActual(new Date()), precio_unitario: '', iva_tasa: '0.16' }),
    (p) => {
      required(p.vigente_desde, { message: 'Elige el mes' });
      required(p.precio_unitario, { message: 'Escribe el precio' });
      pattern(p.precio_unitario, /^\d{1,4}(\.\d{1,6})?$/, {
        message: 'Número con hasta 6 decimales, p. ej. 1.20',
      });
      pattern(p.iva_tasa, /^(0(\.\d{1,6})?|1(\.0{1,6})?)$/, {
        message: 'Entre 0 y 1, p. ej. 0.16',
      });
    },
    {
      submission: {
        action: async (f) => {
          const v = f().value();
          this.busy.set(true);
          this.saved.set(false);
          this.problem.set(null);
          try {
            await this.api.setTarifa(this.tenantId(), {
              vigente_desde: v.vigente_desde,
              precio_unitario: v.precio_unitario.trim(),
              iva_tasa: v.iva_tasa.trim() || undefined,
            });
            this.saved.set(true);
            this.tarifas.reload();
          } catch (e) {
            this.problem.set(this.errors.report(e));
          } finally {
            this.busy.set(false);
          }
          return undefined;
        },
      },
    },
  );
}
