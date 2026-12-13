import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import {
  CONFIG,
  FakeAuthGateway,
  clickButton,
  settle,
  submitForm,
  typeInto,
} from '../../testing/fakes';
import { CLIENTE, SUPER, entrarComo } from '../../testing/sesion';
import { AdminApi } from '../core/api/admin-api';
import { ApiError } from '../core/api/api-error';
import type { Tendencia } from '../core/api/models';
import { AuthGateway } from '../core/auth/auth-gateway';
import { AuthStore } from '../core/auth/auth-store';
import { RUNTIME_CONFIG } from '../core/config';
import { Auditoria } from './auditoria/auditoria';
import { EmisoresList } from './emisores/emisores-list';
import { Inicio } from './inicio/inicio';
import { Shell } from './shell/shell';
import { TenantsList } from './tenants/tenants-list';

/** `n` días completos con 10 timbres más cada día y 1 fallo de cada 10, y el día en curso. */
function tendencia(n: number): Tendencia {
  const hoy = Date.parse('2026-12-12T06:00:00Z');
  const puntos = Array.from({ length: n + 1 }, (_, x) => ({
    inicio: new Date(hoy - (n - x) * 86_400_000).toISOString(),
    solicitudes: 100 + 10 * x,
    timbrados: 90 + 9 * x,
    fallos: 10 + x,
    latencia_p95_ms: 900,
    completo: x < n,
  }));
  return { desde: puntos[0].inicio, hasta: '2026-12-12T20:00:00Z', por: 'dia', puntos };
}

describe('páginas', () => {
  let api: Record<string, ReturnType<typeof vi.fn>>;
  let gw: FakeAuthGateway;
  let navigate: ReturnType<typeof vi.spyOn>;

  beforeEach(async () => {
    gw = new FakeAuthGateway();
    api = {
      getSaldo: vi.fn().mockResolvedValue({
        timbres_disponibles: 50,
        timbres_usados: 950,
        ilimitado: false,
        consultado_at: '2026-12-08T10:00:00Z',
      }),
      getTendencia: vi.fn().mockResolvedValue(tendencia(84)),
      listTenants: vi.fn().mockResolvedValue({
        items: [
          { id: 'cliente-erp', name: 'Cliente ERP', emisores: [], active: false, version: 1 },
        ],
      }),
      createTenant: vi.fn().mockResolvedValue({ id: 'nuevo-tenant' }),
      listEmisores: vi.fn(async ({ cursor }: { cursor?: string }) => ({
        items: cursor
          ? []
          : [
              {
                rfc: 'EKU9003173C9',
                nombre: 'EKU',
                completitud: { ingreso: { completo: true, motivos: [] } },
                active: true,
              },
            ],
        next_cursor: cursor ? null : 'c2',
      })),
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
    await entrarComo(SUPER);
  });

  it('inicio: saldo bajo resaltado', async () => {
    const f = TestBed.createComponent(Inicio);
    await settle(f);
    expect(f.nativeElement.querySelector('.metric-warn')?.textContent).toContain('50');
  });

  it('inicio: tendencia, cierre del mes y alcance del saldo', async () => {
    const f = TestBed.createComponent(Inicio);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    const [from, to, por] = api['getTendencia'].mock.lastCall as [string, string, string];
    expect(Date.parse(to) - Date.parse(from)).toBe(84 * 86_400_000);
    expect(por).toBe('dia');
    expect(el.textContent).toContain('Al alza.');
    expect(el.textContent).toContain('Sube 63 timbres diarios cada semana.');
    expect(el.querySelector('[data-prueba=cierre]')?.textContent).toContain('diciembre de 2026');
    // Hoy ya se timbró lo estimado: los 50 que quedan se acaban mañana
    expect(el.querySelector('[data-prueba=alcance]')?.textContent).toContain('(1 día)');
    // Más volumen con el mismo porcentaje de fallos no es una alza de fallos
    expect(el.textContent).toContain('En un día promedio falla el 10 % de las solicitudes.');

    expect(el.querySelectorAll('app-grafica-linea')[0].querySelectorAll('tbody tr').length).toBe(
      42,
    );
    clickButton(el, '12 semanas');
    await settle(f);
    expect(el.querySelectorAll('app-grafica-linea')[0].querySelectorAll('tbody tr').length).toBe(
      98,
    );
    expect(api['getTendencia']).toHaveBeenCalledTimes(1);
    clickButton(el, 'Actualizar');
    await settle(f);
    expect(api['getTendencia']).toHaveBeenCalledTimes(2);
    expect(api['getSaldo']).toHaveBeenCalledTimes(2);
  });

  it('inicio: pocos días, ambiente nuevo y falla de la serie', async () => {
    api['getTendencia'].mockResolvedValueOnce(tendencia(3));
    const pocos = TestBed.createComponent(Inicio);
    await settle(pocos);
    expect(pocos.nativeElement.textContent).toContain('Faltan días para ver una tendencia');
    expect(pocos.nativeElement.querySelector('[data-prueba=cierre]')).toBeNull();

    api['getTendencia'].mockResolvedValueOnce({ ...tendencia(0), puntos: [] });
    const nuevo = TestBed.createComponent(Inicio);
    await settle(nuevo);
    expect(nuevo.nativeElement.textContent).toContain('Todavía no hay timbrado');
    expect(nuevo.nativeElement.querySelector('app-grafica-linea')).toBeNull();

    api['getTendencia'].mockRejectedValueOnce(
      new ApiError(503, 'unavailable', 'storage_unavailable', 'Sin base'),
    );
    const falla = TestBed.createComponent(Inicio);
    await settle(falla);
    expect(falla.nativeElement.textContent).toContain('Sin base');
    // El saldo no depende de la serie
    expect(falla.nativeElement.querySelector('.metric-warn')?.textContent).toContain('50');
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

  it('inicio del cliente: sin saldo del PAC y con su certificado por vencer', async () => {
    const enDias = (d: number) => new Date(Date.now() + d * 86_400_000).toISOString();
    api['listEmisores'].mockResolvedValue({
      items: [
        {
          rfc: 'EKU9003173C9',
          active: true,
          certificados: [{ numero: '1', valido_desde: enDias(-1000), valido_hasta: enDias(5.5) }],
        },
        { rfc: 'IIA040805DZ4', active: true },
      ],
    });
    await entrarComo(CLIENTE);
    const f = TestBed.createComponent(Inicio);
    await settle(f);
    const texto = f.nativeElement.textContent;
    expect(api['getSaldo']).not.toHaveBeenCalled();
    expect(texto).not.toContain('Timbres del PAC');
    expect(texto).toContain('vence en 5 días');
    expect(texto).toContain('Hay 1 más por atender');
    expect(texto).toContain('Es el primero en vencer de 2 RFC.');
  });

  it('inicio sin timbres: a cada rol, su siguiente paso', async () => {
    api['getTendencia'].mockResolvedValue({ ...tendencia(0), puntos: [] });
    const enlace = async () => {
      const f = TestBed.createComponent(Inicio);
      await settle(f);
      return !!f.nativeElement.querySelector('a[href="/alta"]');
    };
    expect(await enlace()).toBe(true);
    await entrarComo(CLIENTE);
    expect(await enlace()).toBe(false);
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

  it('shell: un solo menú que sale de los permisos', async () => {
    const menu = async () => {
      const f = TestBed.createComponent(Shell);
      await settle(f);
      const el: HTMLElement = f.nativeElement;
      return {
        texto: el.textContent ?? '',
        rutas: [...el.querySelectorAll('nav a')].map((a) => a.getAttribute('href')),
      };
    };
    const s = await menu();
    expect(s.rutas).toEqual([
      '/',
      '/reportes',
      '/operacion',
      '/alta',
      '/tenants',
      '/emisores',
      '/certificados',
      '/facturacion',
      '/usuarios',
      '/auditoria',
    ]);
    await entrarComo(CLIENTE);
    const c = await menu();
    expect(c.rutas).toEqual([
      '/',
      '/reportes',
      '/operacion',
      '/emisores',
      '/certificados',
      '/tokens',
      '/facturacion',
    ]);
    expect(c.texto).toContain('Mis RFC');
    expect(c.texto).toContain('Solo ves lo de ACME.');
  });

  it('shell: salir cierra la sesión', async () => {
    const byUrl = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const f = TestBed.createComponent(Shell);
    await settle(f);
    expect(f.nativeElement.textContent).toContain('Persona Super');
    [...(f.nativeElement as HTMLElement).querySelectorAll('button')]
      .find((b) => b.textContent?.trim() === 'Salir')!
      .click();
    await settle(f);
    expect(gw.calls).toContain('signOut');
    expect(byUrl).toHaveBeenCalledWith('/entrar');
  });
});
