import { TestBed } from '@angular/core/testing';

import { FakeAuthGateway } from '../../../testing/fakes';
import { AuthError, AuthGateway, toAuthError } from './auth-gateway';
import { AuthStore } from './auth-store';

describe('AuthStore', () => {
  let gw: FakeAuthGateway;
  let store: AuthStore;

  beforeEach(() => {
    gw = new FakeAuthGateway();
    TestBed.configureTestingModule({ providers: [{ provide: AuthGateway, useValue: gw }] });
    store = TestBed.inject(AuthStore);
  });

  it('restaura la sesión guardada', async () => {
    gw.user = 'ana@example.com';
    await store.restore();
    expect(store.state()).toEqual({ kind: 'signedIn', email: 'ana@example.com' });
    expect(store.userEmail()).toBe('ana@example.com');
  });

  it('sin sesión queda fuera', async () => {
    await store.restore();
    expect(store.state().kind).toBe('signedOut');
  });

  it('primer acceso: contraseña nueva → alta de TOTP → sesión', async () => {
    gw.steps = [
      { kind: 'newPassword' },
      { kind: 'totpSetup', secret: 'ABC', uri: 'otpauth://totp/x' },
      { kind: 'done' },
    ];
    await store.signIn('  Ana@Example.com ', 'temporal');
    expect(gw.calls).toEqual(['signIn:ana@example.com']);
    expect(store.state().kind).toBe('newPassword');
    await store.confirm('NuevaContraseña#2026');
    expect(store.state()).toEqual({ kind: 'totpSetup', secret: 'ABC', uri: 'otpauth://totp/x' });
    await store.confirm(' 123456 ');
    expect(gw.calls.at(-1)).toBe('confirm:123456');
    expect(store.state()).toEqual({ kind: 'signedIn', email: 'ana@example.com' });
    expect(store.busy()).toBe(false);
  });

  it('un error deja el paso y muestra el mensaje', async () => {
    gw.steps = [
      { kind: 'totpCode' },
      Object.assign(new Error('x'), { name: 'CodeMismatchException' }),
    ];
    await store.signIn('ana@example.com', 'x');
    await store.confirm('000000');
    expect(store.state().kind).toBe('totpCode');
    expect(store.error()).toMatch(/código no es correcto/);
  });

  it('salir siempre limpia el estado, aunque Cognito falle', async () => {
    gw.user = 'ana@example.com';
    await store.restore();
    gw.signOutFails = true;
    await expect(store.signOut()).rejects.toThrow();
    expect(store.state().kind).toBe('signedOut');
  });

  it('expire manda a iniciar sesión con el motivo', () => {
    store.expire('vencida');
    expect(store.state().kind).toBe('signedOut');
    expect(store.error()).toBe('vencida');
  });
});

describe('toAuthError', () => {
  it('no filtra mensajes internos', () => {
    expect(toAuthError(new Error('stack interno')).message).toBe(
      'No se pudo iniciar sesión. Intenta de nuevo.',
    );
    expect(toAuthError({ name: 'UserNotFoundException' }).message).toBe(
      'Correo o contraseña incorrectos.',
    );
    const e = new AuthError('propio');
    expect(toAuthError(e)).toBe(e);
  });
});
