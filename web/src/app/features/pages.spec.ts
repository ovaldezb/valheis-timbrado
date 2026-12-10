import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import { CONFIG, FakeAuthGateway, settle, submitForm, typeInto } from '../../testing/fakes';
import { AdminApi } from '../core/api/admin-api';
import { ApiError } from '../core/api/api-error';
import { AuthGateway } from '../core/auth/auth-gateway';
import { AuthStore } from '../core/auth/auth-store';
import { RUNTIME_CONFIG } from '../core/config';
import { Auditoria } from './auditoria/auditoria';
import { EmisoresList } from './emisores/emisores-list';
import { Inicio } from './inicio/inicio';
import { Shell } from './shell/shell';
import { TenantsList } from './tenants/tenants-list';

describe('páginas', () => {
  let api: Record<string, ReturnType<typeof vi.fn>>;
  let gw: FakeAuthGateway;
  let navigate: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    gw = new FakeAuthGateway();
    api = {
      getSaldo: vi.fn().mockResolvedValue({
        timbres_disponibles: 50,
        timbres_usados: 950,
        ilimitado: false,
        consultado_at: '2026-12-08T10:00:00Z',
      }),
      listTenants: vi.fn().mockResolvedValue({
        items: [
          { id: 'cliente-erp', name: 'Cliente ERP', emisores: [], active: false, version: 1 },
        ],
      }),
      createTenant: vi.fn().mockResolvedValue({ id: 'nuevo-tenant' }),
      listEmisores: vi.fn().mockResolvedValue({
        items: [
          {
            rfc: 'EKU9003173C9',
            nombre: 'EKU',
            completitud: { ingreso: { completo: true, motivos: [] } },
            active: true,
          },
        ],
        next_cursor: 'c2',
      }),
      createEmisor: vi.fn().mockResolvedValue({ rfc: 'EKU9003173C9' }),
      listAudit: vi.fn().mockResolvedValue({
        items: [
          {
            id: '1',
            at: '2026-12-08T10:00:00Z',
            actor: 'console/abc',
            action: 'token.issue',
            resource: 'tenant/x',
            result: 'ok',
            after: { last4: 'x9Qa' },
            correlation_id: 'cid',
          },
        ],
      }),
    };
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: AdminApi, useValue: api },
        { provide: AuthGateway, useValue: gw },
        { provide: RUNTIME_CONFIG, useValue: CONFIG },
      ],
    });
    navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
  });

  it('inicio: saldo bajo resaltado', async () => {
    const f = TestBed.createComponent(Inicio);
    await settle(f);
    expect(f.nativeElement.querySelector('.metric-warn')?.textContent).toContain('50');
  });

  it('inicio: sesión vencida manda a /entrar', async () => {
    api['getSaldo'].mockRejectedValue(
      new ApiError(401, 'authentication', 'session_expired', 'La sesión expiró.'),
    );
    const byUrl = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const f = TestBed.createComponent(Inicio);
    await settle(f);
    expect(byUrl).toHaveBeenCalledWith('/entrar');
    expect(TestBed.inject(AuthStore).state().kind).toBe('signedOut');
  });

  it('tenants: lista y alta con RFC normalizados', async () => {
    const f = TestBed.createComponent(TenantsList);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(el.textContent).toContain('Inactivo');
    typeInto(el, '#t-id', 'Nuevo Tenant');
    submitForm(el);
    await settle(f);
    expect(api['createTenant']).not.toHaveBeenCalled();
    typeInto(el, '#t-id', 'nuevo-tenant');
    typeInto(el, '#t-name', ' Nuevo ');
    typeInto(el, '#t-emisores', 'eku9003173c9');
    submitForm(el);
    await settle(f);
    expect(api['createTenant']).toHaveBeenCalledWith({
      id: 'nuevo-tenant',
      name: 'Nuevo',
      emisores: ['EKU9003173C9'],
    });
    expect(navigate).toHaveBeenCalledWith(['/tenants', 'nuevo-tenant']);
  });

  it('emisores: paginación y alta', async () => {
    const f = TestBed.createComponent(EmisoresList);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(el.textContent).toContain('Ingreso');
    expect(el.textContent).toContain('Cargar más');
    typeInto(el, '#e-rfc', 'EKU9003173C9');
    typeInto(el, '#e-nombre', 'ESCUELA KEMPER URGATE');
    typeInto(el, '#e-cp', '42501');
    typeInto(el, '#e-serie-ingreso', 'FA');
    submitForm(el);
    await settle(f);
    expect(api['createEmisor']).toHaveBeenCalledWith(
      expect.objectContaining({
        rfc: 'EKU9003173C9',
        regimen_fiscal: null,
        series: expect.objectContaining({ ingreso: 'FA', pago: null }),
      }),
    );
    expect(navigate).toHaveBeenCalledWith(['/emisores', 'EKU9003173C9']);
  });

  it('auditoría: filtra y muestra el cambio', async () => {
    const f = TestBed.createComponent(Auditoria);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(el.textContent).toContain('token.issue');
    typeInto(el, '#a-res', ' tenant/x ');
    submitForm(el);
    await settle(f);
    expect(api['listAudit']).toHaveBeenLastCalledWith({
      resource: 'tenant/x',
      action: undefined,
      actor: undefined,
      from: undefined,
      to: undefined,
      cursor: undefined,
    });
  });

  it('shell: salir cierra la sesión', async () => {
    gw.user = 'ana@example.com';
    await TestBed.inject(AuthStore).restore();
    const byUrl = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const f = TestBed.createComponent(Shell);
    await settle(f);
    expect(f.nativeElement.textContent).toContain('ana@example.com');
    [...(f.nativeElement as HTMLElement).querySelectorAll('button')]
      .find((b) => b.textContent?.trim() === 'Salir')!
      .click();
    await settle(f);
    expect(gw.calls).toContain('signOut');
    expect(byUrl).toHaveBeenCalledWith('/entrar');
  });
});
