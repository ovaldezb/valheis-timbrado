import { Component, effect, inject, input, resource, signal } from '@angular/core';
import { FormField, FormRoot, form, maxLength, required } from '@angular/forms/signals';
import { RouterLink } from '@angular/router';

import { AdminApi } from '../../core/api/admin-api';
import type { Tenant } from '../../core/api/models';
import { ErrorReporter, type Problem } from '../../shared/error-reporter';
import { ProblemBox } from '../../shared/problem-box';
import { rfcList } from '../../shared/text';
import { TenantTarifas } from './tenant-tarifas';
import { TenantTokens } from './tenant-tokens';

@Component({
  selector: 'app-tenant-detail',
  imports: [RouterLink, FormField, FormRoot, ProblemBox, TenantTarifas, TenantTokens],
  templateUrl: './tenant-detail.html',
})
export class TenantDetail {
  /** De la ruta /tenants/:id */
  readonly id = input.required<string>();

  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);

  protected readonly tenant = resource({
    params: () => this.id(),
    loader: ({ params }) => this.api.getTenant(params),
  });
  protected readonly loadProblem = this.errors.watch(this.tenant.error);

  protected readonly problem = signal<Problem | null>(null);
  protected readonly saved = signal(false);
  protected readonly busy = signal(false);

  private readonly model = signal({ name: '', emisores: '', active: true });
  protected readonly edit = form(
    this.model,
    (p) => {
      required(p.name, { message: 'Escribe el nombre' });
      maxLength(p.name, 100, { message: 'Máximo 100 caracteres' });
    },
    {
      submission: {
        action: async (f) => {
          const t = this.tenantValue();
          if (!t) return undefined;
          const v = f().value();
          await this.mutate(async () => {
            const updated = await this.api.updateTenant(t.id, {
              version: t.version,
              name: v.name.trim(),
              emisores: rfcList(v.emisores),
              active: v.active,
            });
            this.tenant.set(updated);
            this.saved.set(true);
          });
          return undefined;
        },
      },
    },
  );

  constructor() {
    // Al cargar (o recargar tras un conflicto) el formulario toma los valores actuales
    effect(() => {
      const t = this.tenantValue();
      if (t) {
        this.model.set({ name: t.name, emisores: t.emisores.join(', '), active: t.active });
      }
    });
  }

  protected tenantValue(): Tenant | undefined {
    return this.tenant.hasValue() ? this.tenant.value() : undefined;
  }

  private async mutate(action: () => Promise<void>): Promise<void> {
    this.busy.set(true);
    this.problem.set(null);
    this.saved.set(false);
    try {
      await action();
    } catch (e) {
      this.problem.set(this.errors.report(e));
      // Conflicto de versión: se recarga para mostrar lo que hay ahora
      this.tenant.reload();
    } finally {
      this.busy.set(false);
    }
  }
}
