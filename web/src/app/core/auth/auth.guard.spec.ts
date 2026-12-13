import { TestBed } from '@angular/core/testing';
import {
  Router,
  UrlTree,
  type CanMatchFn,
  type PartialMatchRouteSnapshot,
  type Route,
  type UrlSegment,
} from '@angular/router';

import { FakeAuthGateway } from '../../../testing/fakes';
import { CLIENTE, SUPER } from '../../../testing/sesion';
import { ErrorReporter } from '../../shared/error-reporter';
import { AdminApi } from '../api/admin-api';
import { ApiError } from '../api/api-error';
import { AuthGateway } from './auth-gateway';
import { AuthStore } from './auth-store';
import { conCuentaGuard, permisoGuard, signedInGuard, signedOutGuard } from './auth.guard';
import { SesionStore } from './sesion-store';

describe('guards', () => {
  let gw: FakeAuthGateway;
  let getYo: ReturnType<typeof vi.fn>;

  /** `true`, o la ruta a la que manda. */
  const run = async (g: CanMatchFn): Promise<true | string> => {
    const r = await TestBed.runInInjectionContext(() =>
      g({} as Route, [] as UrlSegment[], {} as PartialMatchRouteSnapshot),
    );
    return r === true ? true : TestBed.inject(Router).serializeUrl(r as UrlTree);
  };

  beforeEach(() => {
    gw = new FakeAuthGateway();
    getYo = vi.fn().mockResolvedValue(SUPER);
    TestBed.configureTestingModule({
      providers: [
        { provide: AuthGateway, useValue: gw },
        { provide: AdminApi, useValue: { getYo } },
      ],
    });
  });

  it('sin sesión: el portal lleva a /entrar', async () => {
    expect(await run(signedInGuard)).toBe('/entrar');
    expect(await run(conCuentaGuard)).toBe('/entrar');
    expect(await run(signedOutGuard)).toBe(true);
    expect(getYo).not.toHaveBeenCalled();
  });

  it('con sesión: /entrar lleva al inicio y el perfil se pide una vez', async () => {
    gw.user = SUPER.email;
    expect(await run(signedInGuard)).toBe(true);
    expect(await run(signedInGuard)).toBe(true);
    expect(getYo).toHaveBeenCalledTimes(1);
    expect(await run(signedOutGuard)).toBe('/');
  });

  it('en Cognito pero sin alta en el portal: /sin-acceso, con el motivo', async () => {
    gw.user = 'nadie@example.com';
    getYo.mockRejectedValue(new ApiError(403, 'authorization', 'sin_acceso', 'No tienes acceso'));
    expect(await run(signedInGuard)).toBe('/sin-acceso');
    expect(await run(conCuentaGuard)).toBe(true);
    const sesion = TestBed.inject(SesionStore);
    expect(sesion.rechazo()).toBe('No tienes acceso');
    expect(sesion.puede('perfil.ver')).toBe(false);
  });

  it('si el perfil no se puede leer no se deja pasar', async () => {
    gw.user = SUPER.email;
    getYo.mockRejectedValue(new Error('red'));
    expect(await run(signedInGuard)).toBe('/sin-acceso');
    getYo.mockRejectedValue(new ApiError(401, 'authentication', 'session_expired', 'Expiró'));
    expect(await run(signedInGuard)).toBe('/entrar');
  });

  it('una página sin permiso lleva al inicio', async () => {
    gw.user = CLIENTE.email;
    getYo.mockResolvedValue(CLIENTE);
    await run(signedInGuard);
    expect(await run(permisoGuard('csd.cargar'))).toBe(true);
    expect(await run(permisoGuard('usuario.administrar'))).toBe('/');
  });

  it('al entrar otra persona no hereda los permisos de la anterior', async () => {
    gw.user = SUPER.email;
    await run(signedInGuard);
    const sesion = TestBed.inject(SesionStore);
    expect(sesion.global()).toBe(true);
    gw.user = CLIENTE.email;
    await TestBed.inject(AuthStore).restore();
    expect(sesion.yo()).toBeNull();
    expect(sesion.global()).toBe(false);
  });

  it('si le quitan el acceso mientras usa el portal, sale de él', async () => {
    gw.user = CLIENTE.email;
    getYo.mockResolvedValue(CLIENTE);
    await run(signedInGuard);
    const ir = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    // El mismo código al emitir un token es un conflicto, no una expulsión
    TestBed.inject(ErrorReporter).report(
      new ApiError(409, 'conflict', 'tenant_inactive', 'El cliente está desactivado'),
    );
    expect(ir).not.toHaveBeenCalled();
    TestBed.inject(ErrorReporter).report(
      new ApiError(403, 'authorization', 'tenant_inactive', 'El cliente está inactivo'),
    );
    expect(ir).toHaveBeenCalledWith('/sin-acceso');
    expect(TestBed.inject(SesionStore).yo()).toBeNull();
  });
});
