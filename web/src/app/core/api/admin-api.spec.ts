import { TestBed } from '@angular/core/testing';

import { CONFIG, FakeSignedHttp, json } from '../../../testing/fakes';
import { AuthError } from '../auth/auth-gateway';
import { RUNTIME_CONFIG } from '../config';
import { AdminApi } from './admin-api';
import { ApiError } from './api-error';
import { SignedHttp } from './signed-http';

const BASE = CONFIG.apiUrl + '/v1/admin';

describe('AdminApi', () => {
  let http: FakeSignedHttp;
  let api: AdminApi;

  beforeEach(() => {
    http = new FakeSignedHttp();
    TestBed.configureTestingModule({
      providers: [
        { provide: RUNTIME_CONFIG, useValue: CONFIG },
        { provide: SignedHttp, useValue: http },
      ],
    });
    api = TestBed.inject(AdminApi);
  });

  it('GET con query: omite vacíos y codifica', async () => {
    http.responses = [json(200, { items: [], next_cursor: null })];
    await api.listAudit({ resource: 'tenant/a b', actor: '', cursor: 'c&1', limit: 20 });
    expect(http.requests[0]).toMatchObject({
      method: 'GET',
      url: `${BASE}/auditoria?resource=tenant%2Fa+b&cursor=c%261&limit=20`,
      body: undefined,
    });
  });

  it('POST/PATCH mandan JSON con la versión', async () => {
    http.responses = [json(200, { id: 'x' })];
    await api.updateTenant('cliente-erp', { version: 3, active: false });
    expect(http.requests[0]).toMatchObject({
      method: 'PATCH',
      url: `${BASE}/tenants/cliente-erp`,
      body: { version: 3, active: false },
      headers: { 'Content-Type': 'application/json' },
    });
  });

  it('codifica los segmentos y rechaza subir de nivel', async () => {
    http.responses = [json(200, {})];
    await api.getEmisor('A&B010101AAA');
    expect(http.requests[0].url).toBe(`${BASE}/emisores/A%26B010101AAA`);
    await expect(api.getEmisor('..')).rejects.toMatchObject({ code: 'invalid_path' });
    await expect(api.revokeToken('a/b', '.')).rejects.toBeInstanceOf(ApiError);
    expect(http.requests).toHaveLength(1);
  });

  it('204 devuelve undefined', async () => {
    http.responses = [json(204, null)];
    await expect(api.revokeToken('cliente-erp', 'x9Qa')).resolves.toBeUndefined();
    expect(http.requests[0]).toMatchObject({
      method: 'DELETE',
      url: `${BASE}/tenants/cliente-erp/tokens/x9Qa`,
    });
  });

  it('error del contrato: tipo, código, campos e id de correlación', async () => {
    http.responses = [
      json(
        422,
        {
          error: {
            type: 'validation',
            code: 'invalid',
            message: 'Datos inválidos',
            fields: [{ path: 'rfc', reason: 'x' }],
          },
        },
        { 'X-Correlation-Id': 'cid-9' },
      ),
    ];
    const e = (await api
      .createTenant({ id: 'x', name: 'y', emisores: [] })
      .catch((x: unknown) => x)) as ApiError;
    expect(e).toBeInstanceOf(ApiError);
    expect([e.status, e.type, e.code, e.message, e.correlationId]).toEqual([
      422,
      'validation',
      'invalid',
      'Datos inválidos',
      'cid-9',
    ]);
    expect(e.fields).toEqual([{ path: 'rfc', reason: 'x' }]);
    expect(e.sessionExpired).toBe(false);
  });

  it('detalle CSV: pide text/csv y devuelve el archivo; los errores siguen siendo ApiError', async () => {
    http.responses = [
      new Response('\uFEFFfecha_timbrado,uuid\n', {
        status: 200,
        headers: { 'Content-Type': 'text/csv; charset=utf-8' },
      }),
      json(404, { error: { type: 'not_found', code: 'tenant_not_found', message: 'No existe' } }),
    ];
    const blob = await api.detalleFacturable('2026-11', 'acme');
    expect(http.requests[0]).toMatchObject({
      method: 'GET',
      url: `${BASE}/facturacion/2026-11/tenants/acme/detalle`,
      headers: { Accept: 'text/csv' },
    });
    expect(await blob.text()).toContain('fecha_timbrado,uuid');
    await expect(api.detalleFacturable('2026-11', 'x')).rejects.toMatchObject({
      code: 'tenant_not_found',
    });
  });

  it('errores de API Gateway: 403 genérico y token vencido', async () => {
    http.responses = [
      json(403, { message: 'User is not authorized' }),
      json(403, { message: 'The security token included in the request is expired' }),
    ];
    const denied = (await api.getSaldo().catch((x: unknown) => x)) as ApiError;
    expect([denied.type, denied.sessionExpired]).toEqual(['authorization', false]);
    const expired = (await api.getSaldo().catch((x: unknown) => x)) as ApiError;
    expect([expired.code, expired.sessionExpired]).toEqual(['session_expired', true]);
  });

  it('sin credenciales: sesión vencida; sin red: error de red', async () => {
    http.responses = [new AuthError('La sesión expiró.'), new TypeError('Failed to fetch')];
    await expect(api.getSaldo()).rejects.toMatchObject({ sessionExpired: true });
    await expect(api.getSaldo()).rejects.toMatchObject({ type: 'network', status: 0 });
  });
});

describe('AdminApi: cada operación con su método y ruta del contrato', () => {
  const R = 'EKU9003173C9';
  const casos: [string, (a: AdminApi) => Promise<unknown>, string, string, unknown?][] = [
    ['listEmisores', (a) => a.listEmisores({ active: true }), 'GET', '/emisores?active=true'],
    [
      'createEmisor',
      (a) => a.createEmisor({ rfc: R, nombre: 'X', codigo_postal: '42501' }),
      'POST',
      '/emisores',
      { rfc: R, nombre: 'X', codigo_postal: '42501' },
    ],
    [
      'updateEmisor',
      (a) => a.updateEmisor(R, { version: 1 }),
      'PATCH',
      `/emisores/${R}`,
      { version: 1 },
    ],
    ['listCsd', (a) => a.listCsd(R), 'GET', `/emisores/${R}/csd`],
    [
      'uploadCsd',
      (a) => a.uploadCsd(R, { cer_base64: 'c', key_base64: 'k', password: 'p' }),
      'POST',
      `/emisores/${R}/csd`,
      { cer_base64: 'c', key_base64: 'k', password: 'p' },
    ],
    ['disableCsd', (a) => a.disableCsd(R, '300010'), 'DELETE', `/emisores/${R}/csd/300010`],
    [
      'listPlantillas',
      (a) => a.listPlantillas(R, { limit: 5 }),
      'GET',
      `/emisores/${R}/plantillas?limit=5`,
    ],
    [
      'createPlantilla',
      (a) =>
        a.createPlantilla(R, {
          clave: 'x',
          clave_prod_serv: '1',
          clave_unidad: 'E48',
          descripcion: 'd',
          objeto_imp: '02',
          impuestos: [],
        }),
      'POST',
      `/emisores/${R}/plantillas`,
    ],
    [
      'updatePlantilla',
      (a) => a.updatePlantilla(R, 'x', { version: 4, active: false }),
      'PATCH',
      `/emisores/${R}/plantillas/x`,
      { version: 4, active: false },
    ],
    ['listSeries', (a) => a.listSeries(R), 'GET', `/emisores/${R}/series`],
    [
      'setFolioInicial',
      (a) => a.setFolioInicial(R, 'FA', 1500),
      'PUT',
      `/emisores/${R}/series/FA/folio-inicial`,
      { folio: 1500 },
    ],
    ['listTenants', (a) => a.listTenants({ cursor: 'c' }), 'GET', '/tenants?cursor=c'],
    ['getTenant', (a) => a.getTenant('t-1'), 'GET', '/tenants/t-1'],
    [
      'createTenant',
      (a) => a.createTenant({ id: 't-1', name: 'T', emisores: [] }),
      'POST',
      '/tenants',
      { id: 't-1', name: 'T', emisores: [] },
    ],
    ['listTokens', (a) => a.listTokens('t-1'), 'GET', '/tenants/t-1/tokens'],
    ['issueToken', (a) => a.issueToken('t-1'), 'POST', '/tenants/t-1/tokens'],
    ['getSaldo', (a) => a.getSaldo(), 'GET', '/pac/saldo'],
    [
      'getResumenOperacion',
      (a) => a.getResumenOperacion('2026-12-01T06:00:00Z', '2026-12-08T06:00:00Z'),
      'GET',
      '/operacion/resumen?from=2026-12-01T06%3A00%3A00Z&to=2026-12-08T06%3A00%3A00Z',
    ],
    [
      'getTendencia',
      (a) => a.getTendencia('2026-12-01T06:00:00Z', '2026-12-08T06:00:00Z', 'dia'),
      'GET',
      '/operacion/tendencia?from=2026-12-01T06%3A00%3A00Z&to=2026-12-08T06%3A00%3A00Z&por=dia',
    ],
    [
      'listEventos',
      (a) => a.listEventos({ responsable: 'pac', tenant: '', referencia: 'TK/1#2', cursor: 'c1' }),
      'GET',
      '/operacion/eventos?responsable=pac&referencia=TK%2F1%232&cursor=c1',
    ],
    ['getYo', (a) => a.getYo(), 'GET', '/yo'],
    ['listUsuarios', (a) => a.listUsuarios({ cursor: 'c1' }), 'GET', '/usuarios?cursor=c1'],
    [
      'createUsuario',
      (a) =>
        a.createUsuario({ email: 'a@example.com', nombre: 'A', rol: 'admin', tenant_id: 'acme' }),
      'POST',
      '/usuarios',
      { email: 'a@example.com', nombre: 'A', rol: 'admin', tenant_id: 'acme' },
    ],
    [
      'updateUsuario',
      (a) => a.updateUsuario('u/1', { version: 2, active: false }),
      'PATCH',
      '/usuarios/u%2F1',
      { version: 2, active: false },
    ],
    ['reinvitar', (a) => a.reinvitar('u1'), 'POST', '/usuarios/u1/invitacion'],
    [
      'getReporte',
      (a) =>
        a.getReporte('2026-12-01T06:00:00Z', '2026-12-08T06:00:00Z', {
          tenant: 'acme',
          emisor: '',
        }),
      'GET',
      '/reportes/timbrado?from=2026-12-01T06%3A00%3A00Z&to=2026-12-08T06%3A00%3A00Z&tenant=acme',
    ],
    ['listTarifas', (a) => a.listTarifas('acme'), 'GET', '/tenants/acme/tarifas'],
    [
      'setTarifa',
      (a) => a.setTarifa('acme', { vigente_desde: '2026-12', precio_unitario: '1.20' }),
      'PUT',
      '/tenants/acme/tarifas',
      { vigente_desde: '2026-12', precio_unitario: '1.20' },
    ],
    ['getFacturacion', (a) => a.getFacturacion('2026-11'), 'GET', '/facturacion/2026-11'],
    ['cerrarPeriodo', (a) => a.cerrarPeriodo('2026-11'), 'POST', '/facturacion/2026-11/cierre'],
  ];

  it.each(casos)('%s', async (_, call, method, path, body) => {
    const http = new FakeSignedHttp();
    TestBed.configureTestingModule({
      providers: [
        { provide: RUNTIME_CONFIG, useValue: CONFIG },
        { provide: SignedHttp, useValue: http },
      ],
    });
    await call(TestBed.inject(AdminApi));
    expect(http.requests[0].method).toBe(method);
    expect(http.requests[0].url).toBe(BASE + path);
    if (body !== undefined) expect(http.requests[0].body).toEqual(body);
  });
});
