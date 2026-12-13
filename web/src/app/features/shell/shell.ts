import { Component, computed, inject } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';

import { AuthStore } from '../../core/auth/auth-store';
import { RUNTIME_CONFIG } from '../../core/config';

@Component({
  selector: 'app-shell',
  imports: [RouterOutlet, RouterLink, RouterLinkActive],
  template: `
    <a class="btn btn-sm btn-accent absolute -top-20 left-4 z-50 focus:top-4" href="#contenido"
      >Saltar al contenido</a
    >
    <div class="drawer lg:drawer-open">
      <input id="menu" type="checkbox" class="drawer-toggle" aria-label="Mostrar el menú" />
      <div class="drawer-content flex min-h-screen flex-col">
        <header
          class="navbar sticky top-0 z-30 gap-2 border-b border-base-300 bg-base-100/95 px-4 backdrop-blur"
        >
          <label for="menu" class="btn btn-square btn-ghost lg:hidden" aria-label="Abrir el menú">
            <i class="ri-menu-line text-xl" aria-hidden="true"></i>
          </label>
          <span
            class="badge gap-1 font-semibold uppercase"
            [class.badge-error]="stage === 'produccion'"
            [class.badge-info]="stage !== 'produccion'"
          >
            <i
              [class]="stage === 'produccion' ? 'ri-alarm-warning-line' : 'ri-flask-line'"
              aria-hidden="true"
            ></i>
            {{ stage }}
          </span>
          <span class="flex-1"></span>
          <span class="hidden items-center gap-2 text-sm sm:flex">
            <span
              class="grid size-8 place-items-center rounded-full bg-secondary text-sm font-semibold text-secondary-content"
              aria-hidden="true"
              >{{ inicial() }}</span
            >
            {{ auth.userEmail() }}
          </span>
          <button type="button" class="btn btn-ghost btn-sm" (click)="salir()">
            <i class="ri-logout-box-r-line text-lg" aria-hidden="true"></i>
            Salir
          </button>
        </header>
        <main id="contenido" class="mx-auto w-full max-w-7xl flex-1 p-4 md:p-8" tabindex="-1">
          <router-outlet />
        </main>
      </div>
      <div class="drawer-side z-40">
        <label for="menu" class="drawer-overlay"><span class="sr-only">Cerrar el menú</span></label>
        <aside class="flex min-h-full w-64 flex-col bg-secondary text-secondary-content">
          <a routerLink="/" class="flex items-center gap-3 px-6 py-5 text-lg font-semibold">
            <span class="grid size-9 place-items-center rounded-box bg-accent text-accent-content">
              <i class="ri-qr-code-line text-xl" aria-hidden="true"></i>
            </span>
            Timbrado
          </a>
          <nav aria-label="Secciones" class="flex-1">
            <ul class="menu w-full gap-1 px-3">
              @for (item of secciones; track item.ruta) {
                <li>
                  <a
                    [routerLink]="item.ruta"
                    routerLinkActive="!bg-primary !text-primary-content shadow-md"
                    [routerLinkActiveOptions]="{ exact: item.ruta === '/' }"
                    ariaCurrentWhenActive="page"
                    class="gap-3 rounded-field py-2.5 text-secondary-content transition-colors hover:bg-white/10"
                  >
                    <i [class]="item.icono + ' text-lg'" aria-hidden="true"></i>
                    {{ item.nombre }}
                  </a>
                </li>
              }
            </ul>
          </nav>
          <p class="px-6 py-4 text-xs text-secondary-content/80">Administración · CFDI 4.0</p>
        </aside>
      </div>
    </div>
  `,
})
export class Shell {
  protected readonly auth = inject(AuthStore);
  protected readonly stage = inject(RUNTIME_CONFIG).stage;
  private readonly router = inject(Router);
  protected readonly inicial = computed(() =>
    (this.auth.userEmail() ?? '?').charAt(0).toUpperCase(),
  );
  protected readonly secciones = [
    { ruta: '/', nombre: 'Inicio', icono: 'ri-dashboard-3-line' },
    { ruta: '/tenants', nombre: 'Tenants', icono: 'ri-building-2-line' },
    { ruta: '/emisores', nombre: 'Emisores', icono: 'ri-file-list-3-line' },
    { ruta: '/operacion', nombre: 'Operación', icono: 'ri-pulse-line' },
    { ruta: '/facturacion', nombre: 'Facturación', icono: 'ri-bill-line' },
    { ruta: '/auditoria', nombre: 'Auditoría', icono: 'ri-shield-check-line' },
  ] as const;

  protected async salir(): Promise<void> {
    await this.auth.signOut();
    await this.router.navigateByUrl('/entrar');
  }
}
