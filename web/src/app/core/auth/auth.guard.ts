import { inject } from '@angular/core';
import { Router, type CanMatchFn } from '@angular/router';

import { AuthStore } from './auth-store';

// inject() solo funciona antes del primer await: se resuelve todo al inicio.

/** Las páginas de la consola exigen sesión; sin ella se va a /entrar. */
export const signedInGuard: CanMatchFn = async () => {
  const auth = inject(AuthStore);
  const router = inject(Router);
  if (auth.state().kind === 'unknown') {
    await auth.restore();
  }
  return auth.signedIn() ? true : router.parseUrl('/entrar');
};

/** /entrar con sesión activa lleva al inicio. */
export const signedOutGuard: CanMatchFn = async () => {
  const auth = inject(AuthStore);
  const router = inject(Router);
  if (auth.state().kind === 'unknown') {
    await auth.restore();
  }
  return auth.signedIn() ? router.parseUrl('/') : true;
};
