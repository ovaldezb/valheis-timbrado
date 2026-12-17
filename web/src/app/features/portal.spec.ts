import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import { CSD, archivoCer } from '../../testing/certificados';
import {
  CONFIG,
  FakeAuthGateway,
  clickButton,
  settle,
  submitForm,
  typeInto,
} from '../../testing/fakes';
import { CLIENTE, SUPER, entrarComo } from '../../testing/sesion';
import { App } from '../app';
import { routes } from '../app.routes';
import { AdminApi } from '../core/api/admin-api';
import { ApiError } from '../core/api/api-error';
import type { Conteo, Emisor, Reporte, Tenant, Usuario } from '../core/api/models';
import { AuthGateway } from '../core/auth/auth-gateway';
import { RUNTIME_CONFIG } from '../core/config';
import { Alta } from './alta/alta';
import { SERIES_SUGERIDAS, foliosPorSerie, hechos, idSugerido } from './alta/alta-pasos';
import { Certificados } from './certificados/certificados';
import { SinAcceso } from './login/sin-acceso';
import { Reportes } from './reportes/reportes';
import { Usuarios } from './usuarios/usuarios';

const DIA = 86_400_000;
const enDias = (d: number) => new Date(Date.now() + d * DIA).toISOString();
const csd = (dias: number) => ({
  numero: '30001000000500003416',
  valido_desde: enDias(dias - 1461),
  valido_hasta: enDias(dias),
});
const emisor = (over: Partial<Emisor> = {}): Emisor => ({
  rfc: 'EKU9003173C9',
  persona: 'moral',
  nombre: 'ESCUELA KEMPER URGATE',
  regimen_fiscal: '601',
  codigo_postal: '42501',
  series: {},
  active: true,
  completitud: {},
  version: 1,
  ...over,
});
const tenant = (over: Partial<Tenant> = {}): Tenant => ({
  id: 'acme',
  name: 'ACME',
  emisores: [],
  active: true,
  version: 1,
  ...over,
});
const c = (solicitudes: number, timbrados: number): Conteo => ({
  solicitudes,
  timbrados,
  fallos: solicitudes - timbrados,
});

let api: Record<string, ReturnType<typeof vi.fn>>;

beforeEach(() => {
  api = {
    listTenants: vi.fn().mockResolvedValue({ items: [tenant({ emisores: ['EKU9003173C9'] })] }),
    listEmisores: vi.fn().mockResolvedValue({ items: [emisor()] }),
  };
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      { provide: AdminApi, useValue: api },
      { provide: AuthGateway, useValue: new FakeAuthGateway() },
      { provide: RUNTIME_CONFIG, useValue: CONFIG },
    ],
  });
});

describe('alta: reglas', () => {
  it('propone un identificador válido a partir del nombre', () => {
    expect(idSugerido('Logística Ñandú, S.A. de C.V.')).toBe('logistica-nandu');
    expect(idSugerido('Comercio del Sur S de RL de CV')).toBe('comercio-del-sur');
    expect(idSugerido('  ¡Hola!  ')).toBe('hola');
    expect(idSugerido('a'.repeat(60))).toHaveLength(40);
  });

  it('una serie lleva una sola numeración', () => {
    const series = { ...SERIES_SUGERIDAS, pago: 'F' };
    const nada = {
      ingreso: '',
      ingreso_carta_porte: '',
      traslado_carta_porte: '',
      pago: '',
      egreso: '',
      nomina: '',
    };
    expect(foliosPorSerie(series, { ...nada, ingreso: '10', pago: '11' })).toEqual({
      conflicto: 'F',
    });
    expect(foliosPorSerie(series, { ...nada, ingreso: '10', pago: '10' })).toEqual({
      folios: new Map([['F', 10]]),
    });
    // Un folio sin serie no cuenta
    expect(foliosPorSerie({ ...series, egreso: ' ' }, { ...nada, egreso: '5' })).toEqual({
      folios: new Map(),
    });
  });

  it('los pasos listos salen de lo guardado', () => {
    const base = { tenant: null, emisor: null, tokens: [], invitado: false };
    expect([...hechos(base, Date.now())]).toEqual([]);
    const completo = {
      tenant: tenant({ emisores: ['EKU9003173C9'] }),
      emisor: emisor({ series: { ingreso: 'F' }, certificados: [csd(9)] }),
      tokens: [{ last4: 'x9Qa', active: true, created_at: '' }],
      invitado: true,
    };
    expect(hechos(completo, Date.now()).size).toBe(6);
    // Ni un CSD vencido ni un token revocado ni un RFC sin vincular cuentan como hechos
    const aMedias = hechos(
      {
        ...completo,
        tenant: tenant(),
        emisor: emisor({ certificados: [csd(-1)] }),
        tokens: [{ last4: 'x9Qa', active: false, created_at: '' }],
      },
      Date.now(),
    );
    expect([...aMedias]).toEqual(['cliente', 'acceso']);
  });
});

describe('Alta', () => {
  beforeEach(async () => {
    let t = tenant();
    let e = emisor();
    Object.assign(api, {
      createTenant: vi.fn(async (b: Partial<Tenant>) => (t = tenant(b))),
      getTenant: vi.fn(async () => t),
      updateTenant: vi.fn(
        async (_: string, b: Partial<Tenant>) => (t = { ...t, ...b, version: 2 }),
      ),
      createEmisor: vi.fn(async (b: Partial<Emisor>) => (e = emisor(b))),
      getEmisor: vi.fn(async () => e),
      updateEmisor: vi.fn(
        async (_: string, b: Partial<Emisor>) => (e = { ...e, ...b, version: 2 }),
      ),
      setFolioInicial: vi.fn().mockResolvedValue({}),
      uploadCsd: vi.fn(async () => {
        e = {
          ...e,
          certificados: [csd(900)],
          completitud: {
            ingreso: { completo: true, motivos: [] },
            pago: { completo: false, motivos: ['sin_serie'] },
          },
        };
        return csd(900);
      }),
      listTokens: vi.fn().mockResolvedValue({ items: [] }),
      issueToken: vi.fn(async () => {
        const nuevo = { last4: 'x9Qa', active: true, created_at: enDias(0) };
        api['listTokens'].mockResolvedValue({ items: [nuevo] });
        return { ...nuevo, token: 'vht_' + 'A'.repeat(39) + 'x9Qa' };
      }),
      createUsuario: vi.fn(async (b: Partial<Usuario>) => ({ ...b, id: 'u9', invitado: true })),
    });
    await entrarComo(SUPER);
  });

  async function render(inputs: Record<string, string> = {}) {
    const f = TestBed.createComponent(Alta);
    for (const [k, v] of Object.entries(inputs)) f.componentRef.setInput(k, v);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    return {
      f,
      el,
      titulo: () => el.querySelector('#paso-titulo')?.textContent?.trim() ?? '',
      enviar: async () => {
        submitForm(el);
        await settle(f);
        await settle(f);
      },
    };
  }
  async function llenarRfc(el: HTMLElement, rfc: string) {
    typeInto(el, '#a-rfc', rfc);
    typeInto(el, '#a-cp', '42501');
    typeInto(el, '#a-nombre', 'ESCUELA KEMPER URGATE');
    typeInto(el, '#a-regimen', '601');
  }

  it('lleva del cliente al primer timbre: cliente, RFC, series, CSD, token y acceso', async () => {
    const { f, el, titulo, enviar } = await render();
    expect(titulo()).toContain('¿Para qué cliente es?');
    await enviar();
    expect(api['createTenant']).not.toHaveBeenCalled();

    typeInto(el, '#a-name', 'Logística Ejemplo');
    await settle(f);
    expect(el.querySelector<HTMLInputElement>('#a-id')!.value).toBe('logistica-ejemplo');
    await enviar();
    expect(api['createTenant']).toHaveBeenCalledWith({
      id: 'logistica-ejemplo',
      name: 'Logística Ejemplo',
      emisores: [],
    });

    expect(titulo()).toContain('¿Qué RFC va a timbrar?');
    await llenarRfc(el, 'eku9003173c9');
    await enviar();
    expect(api['createEmisor']).toHaveBeenCalledWith(
      expect.objectContaining({ rfc: 'EKU9003173C9', regimen_fiscal: '601' }),
    );
    expect(api['updateTenant']).toHaveBeenCalledWith('logistica-ejemplo', {
      version: 1,
      emisores: ['EKU9003173C9'],
    });

    expect(titulo()).toContain('¿Con qué serie timbra cada tipo?');
    await enviar();
    expect(el.textContent).toContain('Escribe al menos una serie');
    clickButton(el, 'Llenar con las usuales');
    await settle(f);
    typeInto(el, '#a-folio-ingreso', '1501');
    typeInto(el, '#a-folio-pago', '1');
    await enviar();
    expect(api['updateEmisor']).toHaveBeenCalledWith('EKU9003173C9', {
      version: 1,
      series: SERIES_SUGERIDAS,
    });
    // El folio 1 ya es el de una serie nueva
    expect(api['setFolioInicial'].mock.calls).toEqual([['EKU9003173C9', 'F', 1501]]);

    expect(titulo()).toContain('Carga el certificado');
    for (const [id, file] of [
      ['#cer', archivoCer(CSD)],
      ['#key', new File(['llave'], 'sello.key')],
    ] as const) {
      const input = el.querySelector<HTMLInputElement>(id)!;
      Object.defineProperty(input, 'files', { value: { item: () => file, length: 1 } });
      input.dispatchEvent(new Event('change'));
    }
    typeInto(el, '#pass', 'secreto');
    submitForm(el);
    await vi.waitFor(async () => {
      await settle(f);
      expect(el.textContent).toContain('El PAC aceptó el certificado');
    });
    clickButton(el, 'Continuar al token');
    await settle(f);

    clickButton(el, 'Emitir token');
    await settle(f);
    await settle(f);
    expect(el.textContent).toContain('5 de 6 pasos listos');
    expect(el.textContent).not.toContain('vht_');
    clickButton(el, 'Continuar al acceso');
    await settle(f);
    expect(el.querySelector('.secret')).toBeNull();

    typeInto(el, '#a-unombre', 'Persona Cliente');
    typeInto(el, '#a-email', 'persona@example.com');
    await enviar();
    expect(api['createUsuario']).toHaveBeenCalledWith({
      nombre: 'Persona Cliente',
      email: 'persona@example.com',
      rol: 'admin',
      tenant_id: 'logistica-ejemplo',
    });
    expect(titulo()).toBe('EKU9003173C9 ya puede timbrar');
    const tipos = [...el.querySelectorAll('[aria-label="Lo que ya puede timbrar"] li')];
    expect(tipos.map((x) => x.textContent?.trim())).toEqual(['Ingreso']);
    expect(el.textContent).toContain('6 de 6 pasos listos');

    clickButton(el, 'Agregar otro RFC a Logística Ejemplo');
    await settle(f);
    expect(titulo()).toContain('¿Qué RFC va a timbrar?');
    expect(el.querySelector<HTMLInputElement>('#a-rfc')!.value).toBe('');
  });

  it('retoma un alta a medias en el primer paso pendiente', async () => {
    api['getTenant'].mockResolvedValue(tenant({ emisores: ['EKU9003173C9'] }));
    api['getEmisor'].mockResolvedValue(emisor({ series: { ingreso: 'F' } }));
    const { el, titulo } = await render({ cliente: 'acme', rfc: 'EKU9003173C9' });
    expect(titulo()).toContain('Carga el certificado');
    expect(el.textContent).toContain('3 de 6 pasos listos');
  });

  it('un RFC de otro cliente no se comparte sin avisar', async () => {
    api['createEmisor'].mockRejectedValue(
      new ApiError(409, 'conflict', 'already_exists', 'Ya existe'),
    );
    api['getTenant'].mockResolvedValue(tenant({ id: 'beta', name: 'Beta' }));
    const { f, el, titulo, enviar } = await render({ cliente: 'beta' });
    await llenarRfc(el, 'EKU9003173C9');
    await enviar();
    expect(el.textContent?.replace(/\s+/g, ' ')).toContain(
      'Lo usa ACME: si continúas, los dos podrán timbrar con él',
    );
    expect(api['updateTenant']).not.toHaveBeenCalled();
    clickButton(el, 'Usar ese RFC');
    await settle(f);
    await settle(f);
    expect(api['updateTenant']).toHaveBeenCalledWith('beta', {
      version: 1,
      emisores: ['EKU9003173C9'],
    });
    expect(titulo()).toContain('¿Con qué serie');
  });

  it('cliente existente, folios en conflicto y error al guardar', async () => {
    const { f, el, titulo, enviar } = await render();
    clickButton(el, 'Ya es cliente');
    await settle(f);
    clickButton(el, 'Continuar con este cliente');
    await settle(f);
    expect(el.textContent).toContain('Elige un cliente.');
    typeInto(el, '#a-tenant', 'acme');
    clickButton(el, 'Continuar con este cliente');
    await settle(f);
    await llenarRfc(el, 'EKU9003173C9');
    await enviar();

    typeInto(el, '#a-serie-ingreso', 'F');
    typeInto(el, '#a-serie-pago', 'F');
    typeInto(el, '#a-folio-ingreso', '10');
    typeInto(el, '#a-folio-pago', '11');
    await enviar();
    expect(el.textContent).toContain('La serie F tiene dos folios distintos');
    expect(api['updateEmisor']).not.toHaveBeenCalled();

    typeInto(el, '#a-folio-pago', '10');
    api['updateEmisor'].mockRejectedValue(
      new ApiError(409, 'conflict', 'version_conflict', 'Alguien más lo cambió'),
    );
    await enviar();
    expect(el.textContent).toContain('Alguien más lo cambió');
    expect(titulo()).toContain('¿Con qué serie');
  });
});

describe('Certificados', () => {
  it('pone primero lo urgente y al renovar lo confirma', async () => {
    const lista = [
      emisor({ rfc: 'IIA040805DZ4', certificados: [csd(800)] }),
      emisor({ certificados: [csd(-2)] }),
      emisor({ rfc: 'KIJ0906199R1' }),
    ];
    api['listEmisores'].mockResolvedValue({ items: lista });
    api['uploadCsd'] = vi.fn().mockResolvedValue(csd(1400));
    await entrarComo(CLIENTE);
    const f = TestBed.createComponent(Certificados);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(el.textContent).toContain('1 vencido, 1 sin certificado');
    expect([...el.querySelectorAll('li a')].map((a) => a.textContent?.trim())).toEqual([
      'EKU9003173C9',
      'KIJ0906199R1',
      'IIA040805DZ4',
    ]);

    el.querySelector<HTMLButtonElement>('[aria-label="Renovar el CSD de EKU9003173C9"]')!.click();
    await settle(f);
    // Uno a la vez: abrir otro cierra el primero
    el.querySelector<HTMLButtonElement>('[aria-label="Cargar el CSD de KIJ0906199R1"]')!.click();
    await settle(f);
    expect(el.querySelectorAll('app-csd-carga').length).toBe(1);
    clickButton(el, 'Cancelar');
    await settle(f);
    expect(el.querySelector('app-csd-carga')).toBeNull();

    el.querySelector<HTMLButtonElement>('[aria-label="Renovar el CSD de EKU9003173C9"]')!.click();
    await settle(f);
    for (const [id, file] of [
      ['#cer', archivoCer(CSD)],
      ['#key', new File(['llave'], 'sello.key')],
    ] as const) {
      const input = el.querySelector<HTMLInputElement>(id)!;
      Object.defineProperty(input, 'files', { value: { item: () => file, length: 1 } });
      input.dispatchEvent(new Event('change'));
    }
    typeInto(el, '#pass', 'secreto');
    submitForm(el);
    await vi.waitFor(async () => {
      await settle(f);
      expect(el.textContent).toContain('CSD renovado');
    });
    expect(api['listEmisores']).toHaveBeenCalledTimes(2);
    expect(el.querySelector('app-csd-carga')).toBeNull();
  });
});

describe('Usuarios', () => {
  const u = (id: string, over: Partial<Usuario> = {}): Usuario => ({
    id,
    email: `${id}@example.com`,
    nombre: `Persona ${id}`,
    rol: 'admin',
    tenant_id: 'acme',
    active: true,
    version: 3,
    created_at: '',
    ...over,
  });

  it('invita, da de baja con confirmación y nadie se toca a sí mismo', async () => {
    Object.assign(api, {
      listUsuarios: vi.fn().mockResolvedValue({
        items: [
          u(SUPER.id, { rol: 'super_admin', tenant_id: undefined }),
          u('u2'),
          u('u3', { active: false }),
        ],
      }),
      createUsuario: vi.fn(async (b: Partial<Usuario>) => ({ ...b, invitado: true })),
      updateUsuario: vi.fn().mockResolvedValue({}),
      reinvitar: vi.fn().mockResolvedValue(undefined),
    });
    await entrarComo(SUPER);
    const f = TestBed.createComponent(Usuarios);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    const filas = [...el.querySelectorAll('li')];
    expect(filas[0].textContent).toContain('(tú)');
    expect(filas[0].querySelector('button')).toBeNull();
    expect(filas[1].textContent).toContain('Administrador de ACME');

    clickButton(el, 'Quitar acceso');
    await settle(f);
    expect(api['updateUsuario']).not.toHaveBeenCalled();
    clickButton(el, 'Quitar acceso');
    await settle(f);
    expect(api['updateUsuario']).toHaveBeenCalledWith('u2', { version: 3, active: false });
    expect(el.textContent).toContain('Persona u2 ya no puede entrar.');
    clickButton(el, 'Devolver acceso');
    await settle(f);
    expect(api['updateUsuario']).toHaveBeenLastCalledWith('u3', { version: 3, active: true });
    clickButton(el, 'Reenviar invitación');
    await settle(f);
    expect(api['reinvitar']).toHaveBeenCalledWith('u2');

    typeInto(el, '#u-nombre', 'Nueva Persona');
    typeInto(el, '#u-email', 'nueva@example.com');
    submitForm(el);
    await settle(f);
    // Un administrador de cliente sin cliente no se invita
    expect(api['createUsuario']).not.toHaveBeenCalled();
    expect(el.textContent).toContain('Elige el cliente');
    typeInto(el, '#u-tenant', 'acme');
    submitForm(el);
    await settle(f);
    expect(api['createUsuario']).toHaveBeenCalledWith({
      nombre: 'Nueva Persona',
      email: 'nueva@example.com',
      rol: 'admin',
      tenant_id: 'acme',
    });
    expect(el.textContent).toContain('Invitación enviada a nueva@example.com');

    api['createUsuario'].mockRejectedValue(
      new ApiError(409, 'conflict', 'already_exists', 'Ese correo ya tiene acceso'),
    );
    typeInto(el, '#u-rol', 'super_admin');
    await settle(f);
    expect(el.querySelector('#u-tenant')).toBeNull();
    typeInto(el, '#u-nombre', 'Otra');
    typeInto(el, '#u-email', 'otra@example.com');
    submitForm(el);
    await settle(f);
    expect(api['createUsuario']).toHaveBeenLastCalledWith(
      expect.objectContaining({ rol: 'super_admin', tenant_id: '' }),
    );
    expect(el.textContent).toContain('Ese correo ya tiene acceso');
  });
});

describe('Reportes', () => {
  const reporte = (over: Partial<Reporte> = {}): Reporte => ({
    desde: '2026-11-14T06:00:00Z',
    hasta: '2026-12-12T06:00:00Z',
    anterior_desde: '2026-10-17T06:00:00Z',
    actual: c(2000, 1800),
    anterior: c(1600, 1520),
    por_tenant: [{ clave: 'acme', actual: c(2000, 1800), anterior: c(1600, 1520) }],
    por_emisor: [{ clave: 'EKU9003173C9', actual: c(2000, 1800), anterior: c(1600, 1520) }],
    por_tipo: [{ clave: 'ingreso', actual: c(2000, 1800), anterior: c(1600, 1520) }],
    errores: [
      {
        codigo: 'cfdi40108',
        responsable: 'cliente',
        mensaje: 'Total no coincide',
        cantidad: 150,
        ultimo_at: '',
      },
    ],
    ...over,
  });
  const serie = (n: number, f: (x: number) => number) => ({
    desde: '',
    hasta: '',
    por: 'dia',
    puntos: Array.from({ length: n }, (_, x) => ({
      inicio: new Date(Date.parse('2026-11-14T06:00:00Z') + x * DIA).toISOString(),
      solicitudes: f(x),
      timbrados: f(x),
      fallos: 0,
      latencia_p95_ms: 900,
      completo: true,
    })),
  });

  beforeEach(() => {
    api['getReporte'] = vi.fn().mockResolvedValue(reporte());
    api['getTendencia'] = vi.fn().mockResolvedValue(serie(28, (x) => 50 + 2 * x));
  });

  it('super: compara, dice la tendencia y reparte los fallos', async () => {
    await entrarComo(SUPER);
    const f = TestBed.createComponent(Reportes);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    const [from, to] = api['getReporte'].mock.lastCall as [string, string];
    expect(Date.parse(to) - Date.parse(from)).toBe(28 * DIA);
    expect(el.querySelector('#r-timbres')?.textContent?.trim()).toBe(
      '1,800 timbres, 18 % más que el periodo anterior',
    );
    expect(el.textContent).toContain('sube 14 timbres diarios cada semana');
    // De 95 % a 90 % con miles de solicitudes no es azar
    expect(el.textContent).toContain('Empeoró 5 puntos.');
    expect(el.textContent).toContain('75 %');
    expect(el.querySelector('#r-clientes')).not.toBeNull();

    typeInto(el, '#r-tenant', 'acme');
    await settle(f);
    expect(api['getReporte'].mock.lastCall?.[2]).toEqual({ tenant: 'acme', emisor: '' });
    expect(api['getTendencia'].mock.lastCall?.[3]).toEqual({ tenant: 'acme', emisor: '' });
    expect(el.querySelector('#r-clientes')).toBeNull();
    clickButton(el, '7 días');
    await settle(f);
    const [a, b] = api['getReporte'].mock.lastCall as [string, string];
    expect(Date.parse(b) - Date.parse(a)).toBe(7 * DIA);
  });

  it('cliente: lo suyo, con CSV y sin elegir cliente', async () => {
    api['listEmisores'].mockResolvedValue({
      items: [emisor(), emisor({ rfc: 'IIA040805DZ4' })],
    });
    await entrarComo(CLIENTE);
    const f = TestBed.createComponent(Reportes);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(api['listTenants']).not.toHaveBeenCalled();
    expect(el.querySelector('#r-tenant')).toBeNull();
    expect(el.querySelector('#r-clientes')).toBeNull();
    Object.assign(URL, { createObjectURL: () => 'blob:r', revokeObjectURL: vi.fn() });
    let nombre = '';
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      nombre = this.download;
    });
    clickButton(el, 'Descargar CSV');
    expect(nombre).toBe('reporte-acme-2026-11-14-2026-12-12.csv');
    typeInto(el, '#r-emisor', 'IIA040805DZ4');
    await settle(f);
    expect(api['getReporte'].mock.lastCall?.[2]).toEqual({ tenant: '', emisor: 'IIA040805DZ4' });
    expect(el.querySelector('#r-rfc')).toBeNull();
  });

  it('sin datos con qué comparar no inventa, y una falla se explica', async () => {
    api['getReporte'].mockResolvedValue(
      reporte({
        actual: c(0, 0),
        anterior: c(0, 0),
        por_tenant: [],
        por_emisor: [],
        por_tipo: [],
        errores: [],
      }),
    );
    api['getTendencia'].mockResolvedValue(serie(3, () => 0));
    await entrarComo(SUPER);
    const f = TestBed.createComponent(Reportes);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(el.querySelector('#r-timbres')?.textContent?.trim()).toBe('0 timbres');
    expect(el.textContent).toContain('Ningún fallo en el periodo.');
    expect(el.textContent).toContain('Hacen falta más días');
    api['getReporte'].mockRejectedValue(
      new ApiError(503, 'unavailable', 'storage_unavailable', 'Sin base'),
    );
    clickButton(el, '12 semanas');
    await settle(f);
    expect(el.textContent).toContain('Sin base');
  });
});

describe('SinAcceso', () => {
  it('explica, deja reintentar y cambiar de cuenta', async () => {
    await entrarComo(CLIENTE);
    const ir = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const f = TestBed.createComponent(SinAcceso);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(el.textContent).toContain(CLIENTE.email);
    clickButton(el, 'Volver a intentar');
    await settle(f);
    expect(ir).toHaveBeenLastCalledWith('/');
    clickButton(el, 'Entrar con otra cuenta');
    await settle(f);
    expect(ir).toHaveBeenLastCalledWith('/entrar');
  });
});

describe('rutas por rol', () => {
  beforeEach(() => {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        provideRouter(routes),
        { provide: AdminApi, useValue: api },
        { provide: AuthGateway, useValue: new FakeAuthGateway() },
        { provide: RUNTIME_CONFIG, useValue: CONFIG },
      ],
    });
    // Las páginas piden más cosas de las que importan aquí
    const nunca = () => new Promise(() => undefined);
    for (const m of [
      'getTendencia',
      'getSaldo',
      'getReporte',
      'getResumenOperacion',
      'listEventos',
      'listUsuarios',
      'listAudit',
      'getFacturacion',
      'listTokens',
      'getTenant',
      'listTenants',
      'listEmisores',
      'getEmisor',
      'listCsd',
      'listSeries',
      'listPlantillas',
      'listTarifas',
    ]) {
      api[m] = vi.fn(nunca);
    }
  });

  it.each([
    ['cliente', CLIENTE, ['/', '/reportes', '/operacion', '/emisores', '/certificados', '/tokens']],
    ['super', SUPER, ['/', '/reportes', '/alta', '/tenants', '/usuarios', '/auditoria']],
  ] as const)('%s entra a lo suyo', async (_, yo, paginas) => {
    await entrarComo(yo);
    const h = await RouterTestingHarness.create();
    for (const p of paginas) {
      await h.navigateByUrl(p);
      expect(TestBed.inject(Router).url).toBe(p);
    }
  });

  it('el cliente no abre las páginas de la plataforma aunque escriba la dirección', async () => {
    await entrarComo(CLIENTE);
    const h = await RouterTestingHarness.create();
    for (const p of ['/alta', '/tenants', '/tenants/otro', '/usuarios', '/auditoria']) {
      await h.navigateByUrl(p);
      expect(TestBed.inject(Router).url).toBe('/');
    }
  });

  it('mientras se comprueba el acceso la pantalla no queda en blanco', async () => {
    const f = TestBed.createComponent(App);
    await f.whenStable();
    expect(f.nativeElement.textContent).toContain('Comprobando tu acceso');
    await TestBed.inject(Router).navigateByUrl('/entrar');
    await settle(f);
    expect(f.nativeElement.textContent).not.toContain('Comprobando tu acceso');
  });
});
