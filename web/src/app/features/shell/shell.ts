import { Component, inject } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';

import { AuthStore } from '../../core/auth/auth-store';
import { RUNTIME_CONFIG } from '../../core/config';

@Component({
  selector: 'app-shell',
  imports: [RouterOutlet, RouterLink, RouterLinkActive],
  template: `
    <a class="skip" href="#contenido">Saltar al contenido</a>
    <header class="topbar">
      <span class="brand">Timbrado</span>
      <span class="badge" [class.badge-prod]="stage === 'produccion'">{{ stage }}</span>
      <nav aria-label="Secciones">
        <a
          routerLink="/"
          routerLinkActive="active"
          [routerLinkActiveOptions]="{ exact: true }"
          ariaCurrentWhenActive="page"
          >Inicio</a
        >
        <a routerLink="/tenants" routerLinkActive="active" ariaCurrentWhenActive="page">Tenants</a>
        <a routerLink="/emisores" routerLinkActive="active" ariaCurrentWhenActive="page"
          >Emisores</a
        >
        <a routerLink="/auditoria" routerLinkActive="active" ariaCurrentWhenActive="page"
          >Auditoría</a
        >
      </nav>
      <span class="spacer"></span>
      <span class="muted small">{{ auth.userEmail() }}</span>
      <button type="button" class="btn btn-secondary" (click)="salir()">Salir</button>
    </header>
    <main id="contenido" class="content" tabindex="-1">
      <router-outlet />
    </main>
  `,
})
export class Shell {
  protected readonly auth = inject(AuthStore);
  protected readonly stage = inject(RUNTIME_CONFIG).stage;
  private readonly router = inject(Router);

  protected async salir(): Promise<void> {
    await this.auth.signOut();
    await this.router.navigateByUrl('/entrar');
  }
}
