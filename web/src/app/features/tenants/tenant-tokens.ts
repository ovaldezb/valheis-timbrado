import { DatePipe } from '@angular/common';
import { Component, inject, input, output, resource, signal } from '@angular/core';

import { AdminApi } from '../../core/api/admin-api';
import type { IssuedToken } from '../../core/api/models';
import { ErrorReporter, type Problem } from '../../shared/error-reporter';
import { ProblemBox } from '../../shared/problem-box';
import { Secreto } from '../../shared/secreto';

/** Emite, lista y revoca los tokens de un cliente. Del token solo quedan su huella y sus últimos 4 caracteres. */
@Component({
  selector: 'app-tenant-tokens',
  host: { class: 'block' },
  imports: [DatePipe, ProblemBox, Secreto],
  template: `
    <section class="card border border-base-300 bg-base-100 shadow-sm" aria-labelledby="tokens">
      <div class="card-body">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 id="tokens" class="section-title">
            <i class="ri-key-2-line text-primary" aria-hidden="true"></i> Tokens
          </h2>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            (click)="issue()"
            [disabled]="busy() || !activo()"
          >
            <i class="ri-add-line" aria-hidden="true"></i>
            Emitir token
          </button>
        </div>

        <app-problem [problem]="problem()" />
        @if (issued(); as tok) {
          <div
            class="alert alert-warning items-start shadow-md motion-safe:animate-aparece"
            role="alert"
          >
            <i class="ri-alarm-warning-line text-2xl" aria-hidden="true"></i>
            <div class="w-full min-w-0 space-y-2">
              <p class="font-semibold">Copia el token ahora: no se vuelve a mostrar.</p>
              <p class="text-sm">
                Entrégalo por un canal seguro (gestor de contraseñas compartido), nunca por correo
                ni chat.
              </p>
              <app-secreto [valor]="tok.token">
                <button type="button" class="btn btn-primary btn-sm" (click)="issued.set(null)">
                  Ya lo guardé
                </button>
              </app-secreto>
              <p class="text-sm">
                No lo guardamos: aquí solo verás sus últimos 4 caracteres,
                <code class="font-semibold">{{ tok.last4 }}</code>, para que lo reconozcas.
              </p>
            </div>
          </div>
        }

        <div class="table-box">
          <table class="table">
            <caption class="sr-only">
              Tokens
            </caption>
            <thead>
              <tr>
                <th scope="col">Termina en</th>
                <th scope="col">Emitido</th>
                <th scope="col">Estado</th>
                <th scope="col"><span class="sr-only">Acciones</span></th>
              </tr>
            </thead>
            <tbody>
              @if (tokens.hasValue()) {
                @for (k of tokens.value().items; track k.last4 + k.created_at) {
                  <tr>
                    <td>
                      <code>…{{ k.last4 }}</code>
                    </td>
                    <td class="text-sm">{{ k.created_at | date: 'medium' }}</td>
                    <td>
                      @if (k.active) {
                        <span class="badge badge-sm badge-success gap-1"
                          ><i class="ri-checkbox-circle-fill" aria-hidden="true"></i> Activo</span
                        >
                      } @else {
                        <span class="badge badge-sm badge-neutral gap-1"
                          ><i class="ri-forbid-line" aria-hidden="true"></i> Revocado
                          {{ k.revoked_at | date: 'short' }}</span
                        >
                      }
                    </td>
                    <td class="text-right">
                      @if (k.active) {
                        @if (confirmRevoke() === k.last4) {
                          <div
                            class="flex flex-wrap items-center justify-end gap-2 motion-safe:animate-desliza"
                          >
                            <span class="text-sm"
                              >¿Revocar …{{ k.last4 }}? El cliente deja de poder timbrar con
                              él.</span
                            >
                            <button
                              type="button"
                              class="btn btn-error btn-sm"
                              (click)="revoke(k.last4)"
                              [disabled]="busy()"
                            >
                              Sí, revocar
                            </button>
                            <button
                              type="button"
                              class="btn btn-ghost btn-sm"
                              (click)="confirmRevoke.set(null)"
                            >
                              Cancelar
                            </button>
                          </div>
                        } @else {
                          <button
                            type="button"
                            class="btn btn-outline btn-error btn-sm"
                            (click)="confirmRevoke.set(k.last4)"
                          >
                            <i class="ri-forbid-line" aria-hidden="true"></i>
                            Revocar
                          </button>
                        }
                      }
                    </td>
                  </tr>
                } @empty {
                  <tr>
                    <td colspan="4" class="py-8 text-center text-base-content/70">
                      <i class="ri-key-line block text-3xl" aria-hidden="true"></i>
                      Sin tokens.
                    </td>
                  </tr>
                }
              }
            </tbody>
          </table>
        </div>
        <app-problem [problem]="tokensProblem()" />
        <p class="flex items-center gap-2 text-xs text-base-content/70">
          <i class="ri-time-line" aria-hidden="true"></i>
          Una revocación tarda hasta unos 6 minutos en surtir efecto (cachés).
        </p>
      </div>
    </section>
  `,
})
export class TenantTokens {
  readonly tenantId = input.required<string>();
  readonly activo = input(true);
  readonly emitido = output<string>();

  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);

  protected readonly tokens = resource({
    params: () => this.tenantId(),
    loader: ({ params }) => this.api.listTokens(params),
  });
  protected readonly tokensProblem = this.errors.watch(this.tokens.error);
  protected readonly problem = signal<Problem | null>(null);
  /** El valor del token recién emitido: solo vive en memoria hasta que se descarta. */
  protected readonly issued = signal<IssuedToken | null>(null);
  protected readonly confirmRevoke = signal<string | null>(null);
  protected readonly busy = signal(false);

  protected async issue(): Promise<void> {
    await this.mutate(async () => {
      const t = await this.api.issueToken(this.tenantId());
      this.issued.set(t);
      this.tokens.reload();
      this.emitido.emit(t.last4);
    });
  }

  protected async revoke(last4: string): Promise<void> {
    this.confirmRevoke.set(null);
    await this.mutate(async () => {
      await this.api.revokeToken(this.tenantId(), last4);
      this.tokens.reload();
    });
  }

  private async mutate(action: () => Promise<void>): Promise<void> {
    this.busy.set(true);
    this.problem.set(null);
    try {
      await action();
    } catch (e) {
      this.problem.set(this.errors.report(e));
    } finally {
      this.busy.set(false);
    }
  }
}
