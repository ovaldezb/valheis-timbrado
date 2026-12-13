import type { Routes } from '@angular/router';

import {
  conCuentaGuard,
  permisoGuard,
  signedInGuard,
  signedOutGuard,
} from './core/auth/auth.guard';

export const routes: Routes = [
  {
    path: 'entrar',
    canMatch: [signedOutGuard],
    title: 'Entrar · Timbrado',
    loadComponent: () => import('./features/login/login').then((m) => m.Login),
  },
  {
    path: 'sin-acceso',
    canMatch: [conCuentaGuard],
    title: 'Sin acceso · Timbrado',
    loadComponent: () => import('./features/login/sin-acceso').then((m) => m.SinAcceso),
  },
  {
    path: '',
    canMatch: [signedInGuard],
    loadComponent: () => import('./features/shell/shell').then((m) => m.Shell),
    children: [
      {
        path: '',
        pathMatch: 'full',
        title: 'Inicio · Timbrado',
        loadComponent: () => import('./features/inicio/inicio').then((m) => m.Inicio),
      },
      {
        path: 'alta',
        canMatch: [permisoGuard('tenant.editar')],
        title: 'Alta de RFC · Timbrado',
        loadComponent: () => import('./features/alta/alta').then((m) => m.Alta),
      },
      {
        path: 'reportes',
        canMatch: [permisoGuard('reportes.ver')],
        title: 'Reportes · Timbrado',
        loadComponent: () => import('./features/reportes/reportes').then((m) => m.Reportes),
      },
      {
        path: 'certificados',
        canMatch: [permisoGuard('csd.cargar')],
        title: 'Certificados · Timbrado',
        loadComponent: () =>
          import('./features/certificados/certificados').then((m) => m.Certificados),
      },
      {
        path: 'tokens',
        canMatch: [permisoGuard('token.administrar')],
        title: 'Tokens · Timbrado',
        loadComponent: () => import('./features/tenants/mis-tokens').then((m) => m.MisTokens),
      },
      {
        path: 'usuarios',
        canMatch: [permisoGuard('usuario.administrar')],
        title: 'Usuarios · Timbrado',
        loadComponent: () => import('./features/usuarios/usuarios').then((m) => m.Usuarios),
      },
      {
        path: 'tenants',
        canMatch: [permisoGuard('tenant.listar')],
        title: 'Clientes · Timbrado',
        loadComponent: () => import('./features/tenants/tenants-list').then((m) => m.TenantsList),
      },
      {
        path: 'tenants/:id',
        canMatch: [permisoGuard('tenant.listar')],
        title: 'Cliente · Timbrado',
        loadComponent: () => import('./features/tenants/tenant-detail').then((m) => m.TenantDetail),
      },
      {
        path: 'emisores',
        canMatch: [permisoGuard('emisor.ver')],
        title: 'Emisores · Timbrado',
        loadComponent: () =>
          import('./features/emisores/emisores-list').then((m) => m.EmisoresList),
      },
      {
        path: 'emisores/:rfc',
        canMatch: [permisoGuard('emisor.ver')],
        title: 'Emisor · Timbrado',
        loadComponent: () =>
          import('./features/emisores/emisor-detail').then((m) => m.EmisorDetail),
      },
      {
        path: 'operacion',
        canMatch: [permisoGuard('operacion.ver')],
        title: 'Operación · Timbrado',
        loadComponent: () => import('./features/operacion/operacion').then((m) => m.Operacion),
      },
      {
        path: 'facturacion',
        canMatch: [permisoGuard('facturacion.ver')],
        title: 'Facturación · Timbrado',
        loadComponent: () =>
          import('./features/facturacion/facturacion').then((m) => m.Facturacion),
      },
      {
        path: 'auditoria',
        canMatch: [permisoGuard('auditoria.ver')],
        title: 'Auditoría · Timbrado',
        loadComponent: () => import('./features/auditoria/auditoria').then((m) => m.Auditoria),
      },
    ],
  },
  { path: '**', redirectTo: '' },
];
