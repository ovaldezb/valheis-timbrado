import type { Routes } from '@angular/router';

import { signedInGuard, signedOutGuard } from './core/auth/auth.guard';

export const routes: Routes = [
  {
    path: 'entrar',
    canMatch: [signedOutGuard],
    title: 'Entrar · Consola de timbrado',
    loadComponent: () => import('./features/login/login').then((m) => m.Login),
  },
  {
    path: '',
    canMatch: [signedInGuard],
    loadComponent: () => import('./features/shell/shell').then((m) => m.Shell),
    children: [
      {
        path: '',
        pathMatch: 'full',
        title: 'Inicio · Consola de timbrado',
        loadComponent: () => import('./features/inicio/inicio').then((m) => m.Inicio),
      },
      {
        path: 'tenants',
        title: 'Tenants · Consola de timbrado',
        loadComponent: () => import('./features/tenants/tenants-list').then((m) => m.TenantsList),
      },
      {
        path: 'tenants/:id',
        title: 'Tenant · Consola de timbrado',
        loadComponent: () => import('./features/tenants/tenant-detail').then((m) => m.TenantDetail),
      },
      {
        path: 'emisores',
        title: 'Emisores · Consola de timbrado',
        loadComponent: () =>
          import('./features/emisores/emisores-list').then((m) => m.EmisoresList),
      },
      {
        path: 'emisores/:rfc',
        title: 'Emisor · Consola de timbrado',
        loadComponent: () =>
          import('./features/emisores/emisor-detail').then((m) => m.EmisorDetail),
      },
      {
        path: 'operacion',
        title: 'Operación · Consola de timbrado',
        loadComponent: () => import('./features/operacion/operacion').then((m) => m.Operacion),
      },
      {
        path: 'facturacion',
        title: 'Facturación · Consola de timbrado',
        loadComponent: () =>
          import('./features/facturacion/facturacion').then((m) => m.Facturacion),
      },
      {
        path: 'auditoria',
        title: 'Auditoría · Consola de timbrado',
        loadComponent: () => import('./features/auditoria/auditoria').then((m) => m.Auditoria),
      },
    ],
  },
  { path: '**', redirectTo: '' },
];
