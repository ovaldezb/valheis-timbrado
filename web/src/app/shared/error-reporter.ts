import { Service, computed, effect, inject, untracked, type Signal } from '@angular/core';
import { Router } from '@angular/router';

import { ApiError } from '../core/api/api-error';
import { AuthStore } from '../core/auth/auth-store';
import { SIN_ACCESO, SesionStore } from '../core/auth/sesion-store';

/** Lo que la interfaz muestra de un error. */
export interface Problem {
  readonly message: string;
  readonly fields: readonly {
    readonly path: string;
    readonly reason: string;
    readonly expected?: string;
  }[];
  readonly correlationId: string | null;
}

/** Convierte errores en mensajes y, si la sesión venció, manda a iniciar sesión. */
@Service()
export class ErrorReporter {
  private readonly auth = inject(AuthStore);
  private readonly sesion = inject(SesionStore);
  private readonly router = inject(Router);

  /** Mensaje para la persona; null si no hay error. Sin efectos. */
  describe(e: unknown): Problem | null {
    if (e === undefined || e === null) {
      return null;
    }
    if (e instanceof ApiError) {
      return { message: e.message, fields: e.fields, correlationId: e.correlationId };
    }
    return {
      message: 'Ocurrió un error inesperado. Intenta de nuevo.',
      fields: [],
      correlationId: null,
    };
  }

  /** describe() y, si la sesión venció, vuelve a /entrar. */
  report(e: unknown): Problem | null {
    if (e instanceof ApiError && e.sessionExpired) {
      this.auth.expire(e.message);
      void this.router.navigateByUrl('/entrar');
    }
    // Se le quitó el acceso mientras usaba el portal
    // (tenant_inactive también responde a emitir un token de un cliente inactivo: eso no saca a nadie)
    if (e instanceof ApiError && e.type === 'authorization' && SIN_ACCESO.has(e.code)) {
      this.sesion.rechazar(e);
      void this.router.navigateByUrl('/sin-acceso');
    }
    return this.describe(e);
  }

  /** Para el error de un resource(): se llama en un contexto de inyección (campo del componente). */
  watch(error: Signal<unknown>): Signal<Problem | null> {
    effect(() => {
      const e = error();
      if (e) {
        untracked(() => this.report(e));
      }
    });
    return computed(() => this.describe(error()));
  }
}
