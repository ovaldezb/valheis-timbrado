import { TestBed } from '@angular/core/testing';

import { AdminApi } from '../app/core/api/admin-api';
import type { Permiso, Yo } from '../app/core/api/models';
import { AuthGateway } from '../app/core/auth/auth-gateway';
import { AuthStore } from '../app/core/auth/auth-store';
import { SesionStore } from '../app/core/auth/sesion-store';
import type { FakeAuthGateway } from './fakes';

const DEL_CLIENTE: Permiso[] = [
  'perfil.ver',
  'operacion.ver',
  'reportes.ver',
  'facturacion.ver',
  'tenant.ver',
  'token.administrar',
  'emisor.ver',
  'csd.cargar',
];

/** Los mismos permisos que internal/acceso da a cada rol. */
export const SUPER: Yo = {
  id: 'u-super',
  email: 'super@example.com',
  nombre: 'Persona Super',
  rol: 'super_admin',
  permisos: [
    ...DEL_CLIENTE,
    'facturacion.cerrar',
    'tenant.listar',
    'tenant.editar',
    'tarifa.administrar',
    'emisor.editar',
    'csd.desactivar',
    'saldo.ver',
    'auditoria.ver',
    'usuario.administrar',
  ],
  tenant: null,
};
export const CLIENTE: Yo = {
  id: 'u-cliente',
  email: 'cliente@example.com',
  nombre: 'Persona Cliente',
  rol: 'admin',
  permisos: DEL_CLIENTE,
  tenant: { id: 'acme', nombre: 'ACME', emisores: ['EKU9003173C9'] },
};

/** Entra al portal como esa persona. Va después de configurar el TestBed con AdminApi y AuthGateway. */
export async function entrarComo(yo: Yo): Promise<void> {
  (TestBed.inject(AuthGateway) as FakeAuthGateway).user = yo.email;
  Object.assign(TestBed.inject(AdminApi), { getYo: async () => yo });
  await TestBed.inject(AuthStore).restore();
  if (!(await TestBed.inject(SesionStore).cargar())) throw new Error('la sesión no cargó');
}
