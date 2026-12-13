import { inject } from '@angular/core';
import { Router, type CanMatchFn } from '@angular/router';

import type { Permiso } from '../api/models';
import { AuthStore } from './auth-store';
import { SesionStore } from './sesion-store';

// inject() solo funciona antes del primer await: se resuelve todo al inicio.

/** Las páginas exigen sesión (si no, /entrar) y un usuario dado de alta (si no, /sin-acceso). */
export const signedInGuard: CanMatchFn = async () => {
  const auth = inject(AuthStore);
  const sesion = inject(SesionStore);
  const router = inject(Router);
  if (auth.state().kind === 'unknown') {
    await auth.restore();
  }
  if (auth.signedIn() && (await sesion.cargar())) {
    return true;
  }
  // Cargar la sesión pudo descubrir que Cognito ya la dio por vencida
  return router.parseUrl(auth.signedIn() ? '/sin-acceso' : '/entrar');
};

/** /sin-acceso: con sesión de Cognito, aunque el portal no la reconozca. */
export const conCuentaGuard: CanMatchFn = async () => {
  const auth = inject(AuthStore);
  const router = inject(Router);
  if (auth.state().kind === 'unknown') {
    await auth.restore();
  }
  return auth.signedIn() ? true : router.parseUrl('/entrar');
};

/**
 * Una página que el rol no puede usar lleva al inicio. Es comodidad, no seguridad: quien decide es la
 * API (FR-009). Corre después de signedInGuard, que ya cargó la sesión.
 */
export function permisoGuard(permiso: Permiso): CanMatchFn {
  return () => inject(SesionStore).puede(permiso) || inject(Router).parseUrl('/');
}

/** /entrar con sesión activa lleva al inicio. */
export const signedOutGuard: CanMatchFn = async () => {
  const auth = inject(AuthStore);
  const router = inject(Router);
  if (auth.state().kind === 'unknown') {
    await auth.restore();
  }
  return auth.signedIn() ? router.parseUrl('/') : true;
};
