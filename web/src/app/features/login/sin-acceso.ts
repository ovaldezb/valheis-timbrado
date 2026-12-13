import { Component, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { AuthStore } from '../../core/auth/auth-store';
import { SesionStore } from '../../core/auth/sesion-store';
import { Sello } from '../../shared/sello';

/** La persona existe en Cognito, pero el portal no la deja entrar (o no se pudo averiguar). */
@Component({
  selector: 'app-sin-acceso',
  imports: [Sello],
  template: `
    <main class="grid min-h-screen place-items-center p-4">
      <section class="card w-full max-w-md border border-base-300 bg-base-100">
        <div class="card-body gap-4">
          <app-sello class="size-24 text-3xl" tono="neutral" icono="ri-lock-fill" [avance]="0" />
          <h1 class="text-2xl font-semibold text-secondary">Todavía no puedes entrar</h1>
          <p role="alert">{{ sesion.rechazo() ?? 'No se pudo consultar tu acceso.' }}</p>
          <p class="text-sm text-base-content/75">
            Entraste como <strong>{{ auth.userEmail() }}</strong>.
          </p>
          <div class="flex flex-wrap gap-2">
            <button
              type="button"
              class="btn btn-primary"
              [disabled]="probando()"
              (click)="reintentar()"
            >
              Volver a intentar
            </button>
            <button type="button" class="btn btn-ghost" (click)="salir()">
              Entrar con otra cuenta
            </button>
          </div>
        </div>
      </section>
    </main>
  `,
})
export class SinAcceso {
  protected readonly auth = inject(AuthStore);
  protected readonly sesion = inject(SesionStore);
  private readonly router = inject(Router);
  protected readonly probando = signal(false);

  protected async reintentar(): Promise<void> {
    this.probando.set(true);
    if (await this.sesion.cargar()) {
      await this.router.navigateByUrl('/');
    } else if (!this.auth.signedIn()) {
      await this.router.navigateByUrl('/entrar');
    }
    this.probando.set(false);
  }

  protected async salir(): Promise<void> {
    await this.auth.signOut();
    await this.router.navigateByUrl('/entrar');
  }
}
