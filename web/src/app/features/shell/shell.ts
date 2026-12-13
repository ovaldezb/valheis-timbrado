import { Component, computed, inject } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';

import type { Permiso } from '../../core/api/models';
import { AuthStore } from '../../core/auth/auth-store';
import { SesionStore } from '../../core/auth/sesion-store';
import { RUNTIME_CONFIG } from '../../core/config';
import { Sello } from '../../shared/sello';

interface Seccion {
  readonly ruta: string;
  readonly nombre: string;
  readonly icono: string;
  readonly permiso: Permiso;
  /** Cómo se llama para el administrador de un cliente, si cambia. */
  readonly cliente?: string;
  /** Solo para el administrador de un cliente: el super administrador llega desde Clientes. */
  readonly soloCliente?: boolean;
}

const SECCIONES: readonly Seccion[] = [
  { ruta: '/', nombre: 'Inicio', icono: 'ri-dashboard-3-line', permiso: 'perfil.ver' },
  { ruta: '/reportes', nombre: 'Reportes', icono: 'ri-line-chart-line', permiso: 'reportes.ver' },
  {
    ruta: '/operacion',
    nombre: 'Operación',
    icono: 'ri-pulse-line',
    permiso: 'operacion.ver',
    cliente: 'Solicitudes',
  },
  { ruta: '/alta', nombre: 'Alta de RFC', icono: 'ri-add-box-line', permiso: 'tenant.editar' },
  { ruta: '/tenants', nombre: 'Clientes', icono: 'ri-building-2-line', permiso: 'tenant.listar' },
  {
    ruta: '/emisores',
    nombre: 'Emisores',
    icono: 'ri-file-list-3-line',
    permiso: 'emisor.ver',
    cliente: 'Mis RFC',
  },
  {
    ruta: '/certificados',
    nombre: 'Certificados',
    icono: 'ri-shield-keyhole-line',
    permiso: 'csd.cargar',
  },
  {
    ruta: '/tokens',
    nombre: 'Tokens',
    icono: 'ri-key-2-line',
    permiso: 'token.administrar',
    soloCliente: true,
  },
  {
    ruta: '/facturacion',
    nombre: 'Facturación',
    icono: 'ri-bill-line',
    permiso: 'facturacion.ver',
    cliente: 'Consumo',
  },
  { ruta: '/usuarios', nombre: 'Usuarios', icono: 'ri-team-line', permiso: 'usuario.administrar' },
  {
    ruta: '/auditoria',
    nombre: 'Auditoría',
    icono: 'ri-shield-check-line',
    permiso: 'auditoria.ver',
  },
];

@Component({
  selector: 'app-shell',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, Sello],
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
          <button
            type="button"
            class="btn btn-ghost btn-sm gap-1.5 text-success"
            popovertarget="proteccion"
          >
            <i class="ri-shield-check-fill text-lg" aria-hidden="true"></i>
            <span class="sr-only sm:not-sr-only">Sesión protegida</span>
          </button>
          <div
            id="proteccion"
            popover
            class="inset-auto top-16 right-4 m-0 w-80 max-w-[calc(100vw-2rem)] rounded-box border border-base-300 bg-base-100 p-5 text-base-content shadow-lg motion-safe:animate-aparece"
          >
            <div class="mb-4 flex items-center gap-4">
              <app-sello class="size-16 text-xl" tono="success" [trazar]="true" />
              <p class="text-lg leading-tight font-semibold text-secondary">
                Qué protege tu sesión
              </p>
            </div>
            <ul class="space-y-3 text-sm">
              @for (g of garantias(); track g.icono) {
                <li class="flex gap-3">
                  <i [class]="g.icono + ' text-lg leading-5 text-success'" aria-hidden="true"></i>
                  {{ g.texto }}
                </li>
              }
            </ul>
          </div>
          <span class="hidden items-center gap-2 text-sm sm:flex">
            <span
              class="grid size-8 place-items-center rounded-full bg-secondary text-sm font-semibold text-secondary-content"
              aria-hidden="true"
              >{{ inicial() }}</span
            >
            <span class="leading-tight">
              <span class="block font-medium">{{ nombre() }}</span>
              <span class="block text-xs text-base-content/75">{{ rol() }}</span>
            </span>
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
              @for (item of secciones(); track item.ruta) {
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
          <p class="px-6 py-4 text-xs text-secondary-content/80">CFDI 4.0</p>
        </aside>
      </div>
    </div>
  `,
})
export class Shell {
  protected readonly auth = inject(AuthStore);
  protected readonly stage = inject(RUNTIME_CONFIG).stage;
  private readonly router = inject(Router);
  private readonly sesion = inject(SesionStore);
  protected readonly nombre = computed(
    () => this.sesion.yo()?.nombre || this.auth.userEmail() || '?',
  );
  protected readonly inicial = computed(() => this.nombre().charAt(0).toUpperCase());
  protected readonly rol = computed(() =>
    this.sesion.global() ? 'Super administrador' : (this.sesion.tenant()?.nombre ?? ''),
  );
  /** El menú sale de los permisos: no hay un portal por rol (spec 013). */
  protected readonly secciones = computed(() =>
    SECCIONES.filter(
      (s) => this.sesion.puede(s.permiso) && !(s.soloCliente && this.sesion.global()),
    ).map((s) => ({ ...s, nombre: this.sesion.global() ? s.nombre : (s.cliente ?? s.nombre) })),
  );

  /** Solo lo que de verdad ocurre: cada frase tiene su control en la API o en Cognito. */
  protected readonly garantias = computed(() => [
    {
      icono: 'ri-smartphone-line',
      texto: 'Entraste con tu contraseña y el código de tu teléfono.',
    },
    {
      icono: 'ri-eye-line',
      texto: this.sesion.global()
        ? 'Ves a todos los clientes. Cada cliente ve solo lo suyo.'
        : `Solo ves lo de ${this.sesion.tenant()?.nombre ?? 'tu empresa'}.`,
    },
    {
      icono: 'ri-key-2-line',
      texto:
        'No guardamos la llave de tu CSD ni su contraseña. Tus tokens tampoco: solo una huella que no se puede revertir y sus últimos 4 caracteres.',
    },
    {
      icono: 'ri-history-line',
      texto: 'Cada cambio queda registrado con quién lo hizo y cuándo.',
    },
  ]);

  protected async salir(): Promise<void> {
    await this.auth.signOut();
    await this.router.navigateByUrl('/entrar');
  }
}
