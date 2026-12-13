import { Service, computed, inject, signal } from '@angular/core';

import { AdminApi } from '../api/admin-api';
import { ApiError } from '../api/api-error';
import type { Permiso, Yo } from '../api/models';
import { AuthStore } from './auth-store';

/** Códigos con los que la API dice que la persona no puede entrar al portal. */
export const SIN_ACCESO: ReadonlySet<string> = new Set(['sin_acceso', 'tenant_inactive']);

/**
 * Rol y permisos de quien entró (spec 013). Cognito dice quién es (AuthStore); la API, qué puede hacer.
 */
@Service()
export class SesionStore {
  private readonly api = inject(AdminApi);
  private readonly auth = inject(AuthStore);
  private readonly _yo = signal<{ readonly email: string; readonly yo: Yo } | null>(null);
  private readonly _rechazo = signal<string | null>(null);

  /** null sin sesión, o si la guardada es de otra persona. */
  readonly yo = computed(() => {
    const s = this._yo();
    return s && s.email === this.auth.userEmail() ? s.yo : null;
  });
  /** Por qué no puede entrar, en palabras de la API. */
  readonly rechazo = this._rechazo.asReadonly();
  readonly global = computed(() => this.yo()?.rol === 'super_admin');
  readonly tenant = computed(() => this.yo()?.tenant ?? null);

  puede(p: Permiso): boolean {
    return this.yo()?.permisos.includes(p) ?? false;
  }

  /** Verdadero si la persona tiene acceso. No repite la consulta si ya la hizo. */
  async cargar(): Promise<boolean> {
    if (this.yo()) return true;
    const email = this.auth.userEmail();
    if (!email) return false;
    try {
      this._yo.set({ email, yo: await this.api.getYo() });
      this._rechazo.set(null);
      return true;
    } catch (e) {
      if (e instanceof ApiError && e.sessionExpired) {
        this.auth.expire(e.message);
      } else {
        this.rechazar(e);
      }
      return false;
    }
  }

  /** La API ya no reconoce a la persona: se olvida lo que podía hacer. */
  rechazar(e: unknown): void {
    this._yo.set(null);
    this._rechazo.set(e instanceof ApiError ? e.message : 'No se pudo consultar tu acceso.');
  }
}
