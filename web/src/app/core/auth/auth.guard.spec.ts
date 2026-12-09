import { TestBed } from '@angular/core/testing';
import {
  Router,
  UrlTree,
  type PartialMatchRouteSnapshot,
  type Route,
  type UrlSegment,
} from '@angular/router';

import { FakeAuthGateway } from '../../../testing/fakes';
import { AuthGateway } from './auth-gateway';
import { signedInGuard, signedOutGuard } from './auth.guard';

describe('guards', () => {
  let gw: FakeAuthGateway;
  const run = (g: typeof signedInGuard) =>
    TestBed.runInInjectionContext(() =>
      g({} as Route, [] as UrlSegment[], {} as PartialMatchRouteSnapshot),
    ) as Promise<boolean | UrlTree>;

  beforeEach(() => {
    gw = new FakeAuthGateway();
    TestBed.configureTestingModule({ providers: [{ provide: AuthGateway, useValue: gw }] });
  });

  it('sin sesión: la consola lleva a /entrar', async () => {
    const r = await run(signedInGuard);
    expect(TestBed.inject(Router).serializeUrl(r as UrlTree)).toBe('/entrar');
    expect(await run(signedOutGuard)).toBe(true);
  });

  it('con sesión: /entrar lleva al inicio', async () => {
    gw.user = 'ana@example.com';
    expect(await run(signedInGuard)).toBe(true);
    const r = await run(signedOutGuard);
    expect(TestBed.inject(Router).serializeUrl(r as UrlTree)).toBe('/');
  });
});
