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
    <h1>Inicio</h1>
    <section class="card" aria-labelledby="saldo-titulo">
      <h2 id="saldo-titulo">Timbres del PAC</h2>
      @if (saldo.isLoading()) {
        <p aria-live="polite">Consultando a SW…</p>
      } @else if (saldo.hasValue()) {
        @let s = saldo.value();
        @if (s.ilimitado) {
          <p class="metric">Ilimitados</p>
        } @else {
          <p class="metric" [class.metric-warn]="s.timbres_disponibles < 100">
            {{ s.timbres_disponibles | number }} <span class="muted small">disponibles</span>
          </p>
        }
        @if (s.timbres_usados !== undefined) {
          <p class="muted">Usados: {{ s.timbres_usados | number }}</p>
        }
        <p class="muted small">Consultado {{ s.consultado_at | date: 'medium' }}</p>
      }
      <app-problem [problem]="problem()" />
      <button
        type="button"
        class="btn btn-secondary"
        (click)="saldo.reload()"
        [disabled]="saldo.isLoading()"
      >
        Actualizar
      </button>
    </section>
    <section class="grid-3">
      <a class="card card-link" routerLink="/tenants">
        <h2>Tenants</h2>
        <p class="muted">Clientes de la API y sus tokens.</p>
      </a>
      <a class="card card-link" routerLink="/emisores">
        <h2>Emisores</h2>
        <p class="muted">RFC, CSD, series, folios y plantillas.</p>
      </a>
      <a class="card card-link" routerLink="/auditoria">
        <h2>Auditoría</h2>
        <p class="muted">Quién cambió qué y cuándo.</p>
      </a>
    </section>
  `,
})
export class Inicio {
  private readonly api = inject(AdminApi);
  protected readonly saldo = resource({ loader: () => this.api.getSaldo() });
  protected readonly problem = inject(ErrorReporter).watch(this.saldo.error);
}
