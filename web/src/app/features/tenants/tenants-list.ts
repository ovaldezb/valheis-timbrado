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
    <header class="mb-8 motion-safe:animate-entrada">
      <h1 class="page-title">
        <i class="ri-building-2-line text-primary" aria-hidden="true"></i> Clientes
      </h1>
      <p class="mt-1 text-base-content/75">
        Quién usa la API, con qué RFC timbra y con qué tokens.
      </p>
    </header>

    <div class="grid grid-cols-1 gap-6 xl:grid-cols-3">
      <section
        class="card border border-base-300 bg-base-100 shadow-sm motion-safe:animate-entrada xl:col-span-2"
        aria-labelledby="lista"
      >
        <div class="card-body">
          <h2 id="lista" class="section-title">
            <i class="ri-list-check-3 text-primary" aria-hidden="true"></i> Dados de alta
          </h2>
          <div class="table-box">
            <table class="table">
              <caption class="sr-only">
                Clientes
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
                  <tr class="motion-safe:animate-aparece">
                    <td>
                      <a
                        class="link font-mono font-medium link-primary link-hover"
                        [routerLink]="['/tenants', t.id]"
                        >{{ t.id }}</a
                      >
                    </td>
                    <td>{{ t.name }}</td>
                    <td class="font-mono text-sm">{{ t.emisores.join(', ') || '—' }}</td>
                    <td>
                      <span
                        class="badge badge-sm gap-1"
                        [class.badge-success]="t.active"
                        [class.badge-neutral]="!t.active"
                      >
                        <i
                          [class]="t.active ? 'ri-checkbox-circle-fill' : 'ri-pause-circle-fill'"
                          aria-hidden="true"
                        ></i>
                        {{ t.active ? 'Activo' : 'Inactivo' }}
                      </span>
                    </td>
                  </tr>
                } @empty {
                  @if (!pager.loading()) {
                    <tr>
                      <td colspan="4" class="py-10 text-center text-base-content/70">
                        <i class="ri-inbox-line block text-3xl" aria-hidden="true"></i>
                        No hay clientes.
                      </td>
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
            <button type="button" class="btn btn-ghost btn-sm self-center" (click)="pager.more()">
              <i class="ri-arrow-down-line" aria-hidden="true"></i> Cargar más
            </button>
          }
        </div>
      </section>

      <section
        class="card h-fit border-t-4 border-primary bg-base-100 shadow-sm motion-safe:animate-entrada"
        aria-labelledby="nuevo"
      >
        <div class="card-body">
          <h2 id="nuevo" class="section-title">
            <i class="ri-add-circle-line text-primary" aria-hidden="true"></i> Nuevo cliente
          </h2>
          <form [formRoot]="nuevo" novalidate class="space-y-4">
            <div>
              <label class="field-label" for="t-id">Id</label>
              <input
                id="t-id"
                class="input w-full font-mono"
                [formField]="nuevo.id"
                aria-describedby="t-id-ayuda"
              />
              <p id="t-id-ayuda" class="mt-1 text-xs text-base-content/70">
                3 a 40: minúsculas, números y guiones. No se puede cambiar.
              </p>
              @if (nuevo.id().touched() && nuevo.id().invalid()) {
                <p class="field-error">{{ nuevo.id().errors()[0]?.message }}</p>
              }
            </div>
            <div>
              <label class="field-label" for="t-name">Nombre</label>
              <input id="t-name" class="input w-full" [formField]="nuevo.name" />
              @if (nuevo.name().touched() && nuevo.name().invalid()) {
                <p class="field-error">{{ nuevo.name().errors()[0]?.message }}</p>
              }
            </div>
            <div>
              <label class="field-label" for="t-emisores">RFC de los emisores que puede usar</label>
              <input
                id="t-emisores"
                class="input w-full font-mono"
                [formField]="nuevo.emisores"
                aria-describedby="t-em-ayuda"
              />
              <p id="t-em-ayuda" class="mt-1 text-xs text-base-content/70">
                Separados por coma. Puede quedar vacío.
              </p>
            </div>
            <app-problem [problem]="createProblem()" />
            <button
              type="submit"
              class="btn btn-primary btn-block"
              [disabled]="nuevo().submitting()"
            >
              @if (nuevo().submitting()) {
                <span class="loading loading-spinner loading-sm" aria-hidden="true"></span>
              } @else {
                <i class="ri-add-line" aria-hidden="true"></i>
              }
              Crear
            </button>
          </form>
        </div>
      </section>
    </div>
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
