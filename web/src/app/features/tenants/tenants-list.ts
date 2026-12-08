import { Component, inject, signal } from '@angular/core';
import { FormField, FormRoot, form, maxLength, pattern, required } from '@angular/forms/signals';
import { Router, RouterLink } from '@angular/router';

import { AdminApi } from '../../core/api/admin-api';
import type { Tenant } from '../../core/api/models';
import { ErrorReporter, type Problem } from '../../shared/error-reporter';
import { Pager } from '../../shared/pager';
import { ProblemBox } from '../../shared/problem-box';
import { rfcList } from '../../shared/text';

@Component({
  selector: 'app-tenants-list',
  imports: [RouterLink, FormField, FormRoot, ProblemBox],
  template: `
    <h1>Tenants</h1>
    <section class="card" aria-labelledby="lista">
      <h2 id="lista">Clientes de la API</h2>
      <table>
        <caption class="visually-hidden">
          Tenants
        </caption>
        <thead>
          <tr>
            <th scope="col">Id</th>
            <th scope="col">Nombre</th>
            <th scope="col">Emisores</th>
            <th scope="col">Estado</th>
          </tr>
        </thead>
        <tbody>
          @for (t of pager.items(); track t.id) {
            <tr>
              <td>
                <a [routerLink]="['/tenants', t.id]">{{ t.id }}</a>
              </td>
              <td>{{ t.name }}</td>
              <td>{{ t.emisores.join(', ') || '—' }}</td>
              <td>
                <span class="pill" [class.pill-off]="!t.active">{{
                  t.active ? 'Activo' : 'Inactivo'
                }}</span>
              </td>
            </tr>
          } @empty {
            @if (!pager.loading()) {
              <tr>
                <td colspan="4" class="muted">No hay tenants.</td>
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

    <section class="card" aria-labelledby="nuevo">
      <h2 id="nuevo">Nuevo tenant</h2>
      <form [formRoot]="nuevo" novalidate class="form-grid">
        <div>
          <label for="t-id">Id</label>
          <input id="t-id" [formField]="nuevo.id" aria-describedby="t-id-ayuda" />
          <p id="t-id-ayuda" class="muted small">
            3 a 40: minúsculas, números y guiones. No se puede cambiar.
          </p>
          @if (nuevo.id().touched() && nuevo.id().invalid()) {
            <p class="field-error">{{ nuevo.id().errors()[0]?.message }}</p>
          }
        </div>
        <div>
          <label for="t-name">Nombre</label>
          <input id="t-name" [formField]="nuevo.name" />
          @if (nuevo.name().touched() && nuevo.name().invalid()) {
            <p class="field-error">{{ nuevo.name().errors()[0]?.message }}</p>
          }
        </div>
        <div class="span-2">
          <label for="t-emisores">RFC de los emisores que puede usar</label>
          <input id="t-emisores" [formField]="nuevo.emisores" aria-describedby="t-em-ayuda" />
          <p id="t-em-ayuda" class="muted small">Separados por coma. Puede quedar vacío.</p>
        </div>
        <app-problem class="span-2" [problem]="createProblem()" />
        <div>
          <button type="submit" class="btn btn-primary" [disabled]="nuevo().submitting()">
            Crear
          </button>
        </div>
      </form>
    </section>
  `,
})
export class TenantsList {
  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);
  private readonly router = inject(Router);
  protected readonly pager = new Pager<Tenant>(
    (cursor) => this.api.listTenants({ cursor }),
    this.errors,
  );
  protected readonly createProblem = signal<Problem | null>(null);

  protected readonly nuevo = form(
    signal({ id: '', name: '', emisores: '' }),
    (p) => {
      required(p.id, { message: 'Escribe el id' });
      pattern(p.id, /^[a-z0-9-]{3,40}$/, { message: '3 a 40: minúsculas, números y guiones' });
      required(p.name, { message: 'Escribe el nombre' });
      maxLength(p.name, 100, { message: 'Máximo 100 caracteres' });
    },
    {
      submission: {
        action: async (f) => {
          const v = f().value();
          this.createProblem.set(null);
          try {
            const t = await this.api.createTenant({
              id: v.id,
              name: v.name.trim(),
              emisores: rfcList(v.emisores),
            });
            await this.router.navigate(['/tenants', t.id]);
          } catch (e) {
            this.createProblem.set(this.errors.report(e));
          }
          return undefined;
        },
      },
    },
  );

  constructor() {
    void this.pager.reload();
  }
}
