import { Service, computed, inject, signal } from '@angular/core';

import { AuthError, AuthGateway, toAuthError, type SignInStep } from './auth-gateway';

/** Estado de la sesión que ve la interfaz. */
export type AuthState =
  | { readonly kind: 'unknown' }
  | { readonly kind: 'signedOut' }
  | { readonly kind: 'newPassword' }
  | { readonly kind: 'totpSetup'; readonly secret: string; readonly uri: string }
  | { readonly kind: 'totpCode' }
  | { readonly kind: 'signedIn'; readonly email: string };

/**
 * Máquina de estados del inicio de sesión: contraseña → (contraseña nueva) → (alta de TOTP) →
 * código TOTP → sesión. Solo coordina; Cognito lo maneja el AuthGateway.
 */
@Service()
export class AuthStore {
  private readonly gateway = inject(AuthGateway);
  private readonly _state = signal<AuthState>({ kind: 'unknown' });
  private readonly _error = signal<string | null>(null);
  private readonly _busy = signal(false);
  private email = '';

  readonly state = this._state.asReadonly();
  readonly error = this._error.asReadonly();
  readonly busy = this._busy.asReadonly();
  readonly signedIn = computed(() => this._state().kind === 'signedIn');
  readonly userEmail = computed(() => {
    const s = this._state();
    return s.kind === 'signedIn' ? s.email : null;
  });

  /** Recupera la sesión guardada (al cargar la página). */
  async restore(): Promise<void> {
    const email = await this.gateway.currentUser();
    this._state.set(email ? { kind: 'signedIn', email } : { kind: 'signedOut' });
  }

  signIn(email: string, password: string): Promise<void> {
    this.email = email.trim().toLowerCase();
    return this.run(() => this.gateway.signIn(this.email, password));
  }

  /** Contraseña nueva (primer acceso) o código TOTP, según el paso actual. */
  confirm(response: string): Promise<void> {
    return this.run(() => this.gateway.confirm(response.trim()));
  }

  async signOut(): Promise<void> {
    try {
      await this.gateway.signOut();
    } finally {
      this._state.set({ kind: 'signedOut' });
      this._error.set(null);
    }
  }

  /** La API respondió que la sesión ya no sirve: se pide entrar de nuevo. */
  expire(message = 'La sesión expiró. Vuelve a iniciar sesión.'): void {
    this._state.set({ kind: 'signedOut' });
    this._error.set(message);
  }

  /** Vuelve al formulario de correo y contraseña (por ejemplo, tras un reto expirado). */
  restart(): void {
    this._state.set({ kind: 'signedOut' });
    this._error.set(null);
  }

  private async run(action: () => Promise<SignInStep>): Promise<void> {
    this._busy.set(true);
    this._error.set(null);
    try {
      this.apply(await action());
    } catch (e) {
      const err: AuthError = toAuthError(e);
      this._error.set(err.message);
    } finally {
      this._busy.set(false);
    }
  }

  private apply(step: SignInStep): void {
    switch (step.kind) {
      case 'done':
        this._state.set({ kind: 'signedIn', email: this.email });
        break;
      case 'newPassword':
      case 'totpCode':
        this._state.set({ kind: step.kind });
        break;
      case 'totpSetup':
        this._state.set({ kind: 'totpSetup', secret: step.secret, uri: step.uri });
        break;
    }
  }
}
