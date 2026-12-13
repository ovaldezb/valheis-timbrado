import { Component, inject, signal } from '@angular/core';
import { NavigationEnd, NavigationError, Router, RouterOutlet } from '@angular/router';
import { filter, take } from 'rxjs';

import { Sello } from './shared/sello';

@Component({
  selector: 'app-root',
  imports: [RouterOutlet, Sello],
  template: `
    @if (entrando()) {
      <!-- La primera ruta espera a saber quién es y qué puede: sin esto la pantalla queda en blanco -->
      <div class="grid min-h-screen place-content-center justify-items-center gap-5" role="status">
        <app-sello class="size-32 text-4xl" icono="ri-shield-keyhole-fill" [trazar]="true" />
        <p class="text-base-content/75">Comprobando tu acceso…</p>
      </div>
    }
    <router-outlet />
  `,
})
export class App {
  protected readonly entrando = signal(true);

  constructor() {
    inject(Router)
      .events.pipe(
        filter((e) => e instanceof NavigationEnd || e instanceof NavigationError),
        take(1),
      )
      .subscribe(() => this.entrando.set(false));
  }
}
