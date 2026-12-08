import { DatePipe, DecimalPipe } from '@angular/common';
import { Component, inject, resource } from '@angular/core';
import { RouterLink } from '@angular/router';

import { AdminApi } from '../../core/api/admin-api';
import { ErrorReporter } from '../../shared/error-reporter';
import { ProblemBox } from '../../shared/problem-box';

@Component({
  selector: 'app-inicio',
  imports: [DatePipe, DecimalPipe, RouterLink, ProblemBox],
  template: `
    <header class="mb-8 flex flex-wrap items-end justify-between gap-4 motion-safe:animate-entrada">
      <div>
        <h1 class="page-title">
          <i class="ri-dashboard-3-line text-primary" aria-hidden="true"></i> Inicio
        </h1>
        <p class="mt-1 text-base-content/75">Estado de la plataforma y accesos rápidos.</p>
      </div>
    </header>

    <section
      class="card mb-8 border border-base-300 bg-base-100 shadow-sm motion-safe:animate-entrada"
      aria-labelledby="saldo-titulo"
    >
      <div class="card-body">
        <div class="flex flex-wrap items-center justify-between gap-4">
          <h2 id="saldo-titulo" class="section-title">
            <i class="ri-coins-line text-primary" aria-hidden="true"></i> Timbres del PAC
          </h2>
          <button
            type="button"
            class="btn btn-sm btn-outline btn-primary"
            (click)="saldo.reload()"
            [disabled]="saldo.isLoading()"
          >
            <i
              class="ri-refresh-line"
              [class.animate-spin]="saldo.isLoading()"
              aria-hidden="true"
            ></i>
            Actualizar
          </button>
        </div>
        @if (saldo.isLoading()) {
          <div class="flex gap-4" aria-live="polite">
            <span class="sr-only">Consultando a SW…</span>
            <div class="skeleton h-20 w-48"></div>
            <div class="skeleton h-20 w-48"></div>
          </div>
        } @else if (saldo.hasValue()) {
          @let s = saldo.value();
          <div class="stats stats-vertical w-full sm:stats-horizontal motion-safe:animate-aparece">
            <div class="stat">
              <div class="stat-figure text-3xl text-primary">
                <i class="ri-stack-line" aria-hidden="true"></i>
              </div>
              <div class="stat-title">Disponibles</div>
              @if (s.ilimitado) {
                <div class="stat-value text-secondary">Ilimitados</div>
              } @else {
                <div
                  class="metric stat-value"
                  [class.metric-warn]="s.timbres_disponibles < 100"
                  [class.text-error]="s.timbres_disponibles < 100"
                  [class.text-secondary]="s.timbres_disponibles >= 100"
                >
                  {{ s.timbres_disponibles | number }}
                </div>
                @if (s.timbres_disponibles < 100) {
                  <div class="stat-desc font-medium text-error">Quedan pocos: recarga con SW</div>
                }
              }
            </div>
            @if (s.timbres_usados !== undefined) {
              <div class="stat">
                <div class="stat-figure text-3xl text-accent">
                  <i class="ri-checkbox-circle-line" aria-hidden="true"></i>
                </div>
                <div class="stat-title">Usados</div>
                <div class="stat-value text-secondary">{{ s.timbres_usados | number }}</div>
              </div>
            }
          </div>
          <p class="text-xs text-base-content/70">
            Consultado {{ s.consultado_at | date: 'medium' }}
          </p>
        }
        <app-problem [problem]="problem()" />
      </div>
    </section>

    <section class="grid gap-6 md:grid-cols-3" aria-label="Accesos">
      @for (a of accesos; track a.ruta; let i = $index) {
        <a
          [routerLink]="a.ruta"
          class="group card lift border border-base-300 bg-base-100 motion-safe:animate-entrada"
          [style.animation-delay.ms]="80 * i"
        >
          <div class="card-body">
            <span
              class="grid size-12 place-items-center rounded-box bg-primary text-2xl text-primary-content transition-transform duration-200 group-hover:scale-110 motion-reduce:transition-none"
            >
              <i [class]="a.icono" aria-hidden="true"></i>
            </span>
            <h2 class="card-title text-secondary">
              {{ a.nombre }}
              <i
                class="ri-arrow-right-line opacity-0 transition-all duration-200 group-hover:translate-x-1 group-hover:opacity-100"
                aria-hidden="true"
              ></i>
            </h2>
            <p class="text-base-content/75">{{ a.texto }}</p>
          </div>
        </a>
      }
    </section>
  `,
})
export class Inicio {
  private readonly api = inject(AdminApi);
  protected readonly saldo = resource({ loader: () => this.api.getSaldo() });
  protected readonly problem = inject(ErrorReporter).watch(this.saldo.error);
  protected readonly accesos = [
    {
      ruta: '/tenants',
      nombre: 'Tenants',
      icono: 'ri-building-2-line',
      texto: 'Clientes de la API y sus tokens.',
    },
    {
      ruta: '/emisores',
      nombre: 'Emisores',
      icono: 'ri-file-list-3-line',
      texto: 'RFC, CSD, series, folios y plantillas.',
    },
    {
      ruta: '/auditoria',
      nombre: 'Auditoría',
      icono: 'ri-shield-check-line',
      texto: 'Quién cambió qué y cuándo.',
    },
  ] as const;
}
