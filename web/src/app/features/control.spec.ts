import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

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
import type { EstadoCuenta, ResumenOperacion } from '../core/api/models';
import { AuthGateway } from '../core/auth/auth-gateway';
import { RUNTIME_CONFIG } from '../core/config';
import {
  descargar,
  mesActual,
  mesAnterior,
  pesos,
  porcentaje,
  precio,
  responsable,
} from '../shared/control';
import { Facturacion } from './facturacion/facturacion';
import { Operacion } from './operacion/operacion';
import { TenantTarifas } from './tenants/tenant-tarifas';

const RESUMEN: ResumenOperacion = {
  desde: '2026-12-07T14:00:00Z',
  hasta: '2026-12-08T14:00:00Z',
  solicitudes: 40,
  timbrados: 36,
  fallos: 4,
  por_responsable: { cliente: 3, plataforma: 1 },
  latencia_pac: { p50_ms: 800, p95_ms: 2400 },
  errores: [
    {
      codigo: 'cfdi40108',
      responsable: 'cliente',
      mensaje: 'Total no coincide',
      cantidad: 3,
      ultimo_at: '2026-12-08T13:00:00Z',
    },
  ],
  por_tenant: [{ tenant_id: 'acme', solicitudes: 40, timbrados: 36, fallos: 4 }],
  cancelaciones: { solicitadas: 5, canceladas: 3, rechazadas: 1, pendientes: 1 },
};

function estado(over: Partial<EstadoCuenta> = {}): EstadoCuenta {
  return {
    periodo: '2026-11',
    desde: '2026-11-01T06:00:00Z',
    hasta: '2026-12-01T06:00:00Z',
    moneda: 'MXN',
    tenants: [
      {
        tenant_id: 'acme',
        nombre: 'ACME',
        timbres: 2,
        tarifa: { vigente_desde: '2026-11', precio_unitario: '1.200000', iva_tasa: '0.160000' },
        subtotal: '2.40',
        iva: '0.38',
        total: '2.78',
        avisos: [],
        desglose: [{ emisor: 'EKU9003173C9', tipo: 'ingreso', cantidad: 2 }],
      },
      {
        tenant_id: 'beta',
        nombre: 'Beta',
        timbres: 1,
        tarifa: null,
        subtotal: '0.00',
        iva: '0.00',
        total: '0.00',
        avisos: ['sin_tarifa'],
        desglose: [],
      },
    ],
    totales: { timbres: 3, subtotal: '2.40', iva: '0.38', total: '2.78' },
    conciliacion: {
      facturables: 3,
      consumidos_pac: 4,
      diferencia: 1,
      lecturas: '2026-11-01T06:00:00Z – 2026-11-30T23:00:00Z',
      nota: 'Consumo entre la primera y la última lectura del mes',
    },
    cierre: null,
    diferencias: [],
    calculado_at: '2026-12-08T14:00:00Z',
    ...over,
  };
}

describe('control (spec 007)', () => {
  let api: Record<string, ReturnType<typeof vi.fn>>;

  beforeEach(async () => {
    api = {
      getResumenOperacion: vi.fn().mockResolvedValue(RESUMEN),
      getTendencia: vi.fn().mockImplementation((desde: string, hasta: string, por: string) =>
        Promise.resolve({
          desde,
          hasta,
          por,
          puntos: [
            {
              inicio: desde,
              solicitudes: 40,
              timbrados: 36,
              fallos: 4,
              latencia_p95_ms: 2400,
              completo: true,
            },
          ],
        }),
      ),
      listEventos: vi.fn().mockResolvedValue({
        items: [
          {
            tenant_id: 'acme',
            evento: 'falla_plataforma',
            estatus: 'error',
            solicitada_at: '2026-12-08T13:30:00Z',
            tipo: 'ingreso',
            token_last4: 'x9Qa',
            origen: { ip: '203.0.113.7', user_agent: 'erp/2.1' },
            duracion_ms: 1200,
            correlation_id: 'c-caida',
            llave: 'ing-TK-12345',
            referencia: 'TK-12345',
            responsable: 'plataforma',
            error: {
              origen: 'plataforma',
              tipo: 'unavailable',
              codigo: 'storage_unavailable',
              mensaje: 'Sin almacenamiento',
            },
          },
        ],
        next_cursor: null,
      }),
      getFacturacion: vi.fn().mockResolvedValue(estado()),
      cerrarPeriodo: vi.fn().mockResolvedValue({
        periodo: '2026-11',
        sha256: 'ab',
        actor: 'console/x',
        cerrado_at: '',
      }),
      detalleFacturable: vi.fn().mockResolvedValue(new Blob(['x'])),
      listTarifas: vi.fn().mockResolvedValue({ items: [] }),
      setTarifa: vi.fn().mockResolvedValue({}),
    };
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: AdminApi, useValue: api },
        { provide: AuthGateway, useValue: new FakeAuthGateway() },
        { provide: RUNTIME_CONFIG, useValue: CONFIG },
      ],
    });
    await entrarComo(SUPER);
  });

  it('auxiliares de formato', () => {
    expect(pesos('1234.5')).toContain('1,234.50');
    expect(pesos(undefined)).toBe('—');
    expect(pesos('x')).toBe('x');
    expect(precio('1.200000')).toBe('$1.20');
    expect(precio('0.123400')).toBe('$0.1234');
    expect(precio('3')).toBe('$3.00');
    expect(porcentaje('0.160000')).toBe('16 %');
    expect(mesAnterior(new Date(2026, 0, 15))).toBe('2025-12');
    expect(mesActual(new Date(2026, 8, 1))).toBe('2026-09');
    expect(responsable('pac')?.nombre).toBe('PAC');
    expect(responsable('marte')).toBeUndefined();
  });

  it('descargar crea y libera el enlace', () => {
    const create = vi.fn().mockReturnValue('blob:x');
    const revoke = vi.fn();
    Object.assign(URL, { createObjectURL: create, revokeObjectURL: revoke });
    const click = vi
      .spyOn(HTMLAnchorElement.prototype, 'click')
      .mockImplementation(() => undefined);
    vi.useFakeTimers();
    descargar(new Blob(['x']), 'a.csv');
    vi.runAllTimers();
    vi.useRealTimers();
    expect(click).toHaveBeenCalled();
    expect(revoke).toHaveBeenCalledWith('blob:x');
  });

  it('operación: tablero, responsables y rastreo del evento', async () => {
    const f = TestBed.createComponent(Operacion);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(el.textContent).toContain('90%');
    expect(el.textContent).toContain('2,400 ms');
    expect(el.textContent).toContain('cfdi40108');
    // El rastreo: quién (token), desde dónde (IP, cliente) y por qué
    expect(el.textContent).toContain('x9Qa');
    expect(el.textContent).toContain('203.0.113.7');
    expect(el.textContent).toContain('erp/2.1');
    expect(el.textContent).toContain('Sin almacenamiento');

    // Clic en la tarjeta de un responsable filtra la bitácora
    (el.querySelector('[aria-describedby="ver-plataforma"]') as HTMLButtonElement).click();
    await settle(f);
    expect(api['listEventos']).toHaveBeenLastCalledWith(
      expect.objectContaining({
        operacion: 'timbrado',
        responsable: 'plataforma',
        cursor: undefined,
      }),
    );

    typeInto(el, '#o-emisor', ' eku9003173c9 ');
    typeInto(el, '#o-cid', ' c-caida ');
    submitForm(el);
    await settle(f);
    expect(api['listEventos']).toHaveBeenLastCalledWith(
      expect.objectContaining({ emisor: 'EKU9003173C9', correlation_id: 'c-caida' }),
    );

    // Spec 008: por la referencia (ticket) y la llave del cliente
    expect(el.textContent).toContain('TK-12345');
    expect(el.textContent).toContain('ing-TK-12345');
    typeInto(el, '#o-referencia', ' TK-12345 ');
    typeInto(el, '#o-llave', ' ing-TK-12345 ');
    submitForm(el);
    await settle(f);
    expect(api['listEventos']).toHaveBeenLastCalledWith(
      expect.objectContaining({ referencia: 'TK-12345', llave: 'ing-TK-12345' }),
    );

    clickButton(el, 'Limpiar');
    await settle(f);
    expect(api['listEventos']).toHaveBeenLastCalledWith({
      operacion: undefined,
      tenant: undefined,
      emisor: undefined,
      responsable: undefined,
      codigo: undefined,
      uuid: undefined,
      correlation_id: undefined,
      llave: undefined,
      referencia: undefined,
      from: undefined,
      to: undefined,
      cursor: undefined,
    });

    expect(el.textContent).toContain('Timbrados y fallos por hora');
    expect(api['getTendencia'].mock.lastCall?.[2]).toBe('hora');
    clickButton(el, '7 días');
    f.detectChanges();
    // Mientras llega lo nuevo se queda lo anterior, sin parpadeo
    expect(el.querySelector('app-grafica-barras')).not.toBeNull();
    expect(el.textContent).toContain('2,400 ms');
    await settle(f);
    expect(el.textContent).toContain('Timbrados y fallos por día');
    expect(api['getTendencia'].mock.lastCall?.[2]).toBe('dia');
    const [from, to] = api['getResumenOperacion'].mock.lastCall as [string, string];
    expect(Date.parse(to) - Date.parse(from)).toBe(7 * 24 * 3_600_000);
  });

  it('operación: las cancelaciones van aparte y llevan a la bitácora (spec 009)', async () => {
    const f = TestBed.createComponent(Operacion);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    const tarjeta = el.querySelector('section[aria-labelledby="cancelaciones"]');
    expect(tarjeta?.textContent).toMatch(/Solicitadas\s*5.*Canceladas\s*3.*Rechazadas\s*1/s);
    clickButton(el, 'cfdi40108');
    clickButton(el, 'Ver cancelaciones');
    await settle(f);
    expect(api['listEventos']).toHaveBeenLastCalledWith(
      expect.objectContaining({ operacion: 'cancelacion', codigo: undefined }),
    );

    // Sin cancelaciones en el periodo no ocupa lugar
    api['getResumenOperacion'].mockResolvedValue({
      ...RESUMEN,
      cancelaciones: { solicitadas: 0, canceladas: 0, rechazadas: 0, pendientes: 0 },
    });
    clickButton(el, 'Actualizar');
    await settle(f);
    expect(el.querySelector('section[aria-labelledby="cancelaciones"]')).toBeNull();
  });

  it('operación: filtrar por código y por tenant desde las tablas', async () => {
    const f = TestBed.createComponent(Operacion);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    clickButton(el, 'cfdi40108');
    await settle(f);
    expect(api['listEventos']).toHaveBeenLastCalledWith(
      expect.objectContaining({ codigo: 'cfdi40108' }),
    );
    clickButton(el, 'acme');
    await settle(f);
    expect(api['listEventos']).toHaveBeenLastCalledWith(
      expect.objectContaining({ codigo: 'cfdi40108', tenant: 'acme' }),
    );
    clickButton(el, 'Actualizar');
    await settle(f);
    expect(api['getResumenOperacion']).toHaveBeenCalledTimes(2);
  });

  it('el cliente ve su operación y su consumo, sin nada de la plataforma', async () => {
    await entrarComo(CLIENTE);
    const op = TestBed.createComponent(Operacion);
    await settle(op);
    const el: HTMLElement = op.nativeElement;
    expect(el.querySelector('h1')?.textContent).toContain('Solicitudes');
    expect(el.querySelector('#por-tenant')).toBeNull();
    expect(el.querySelector('#o-tenant')).toBeNull();
    expect(el.querySelector('#o-emisor')).not.toBeNull();

    const fa = TestBed.createComponent(Facturacion);
    await settle(fa);
    expect(fa.nativeElement.querySelector('h1')?.textContent).toContain('Consumo');
    expect(fa.nativeElement.textContent).not.toContain('Cerrar el mes');
  });

  it('facturación: estado abierto, aviso sin tarifa, CSV y cierre con confirmación', async () => {
    const f = TestBed.createComponent(Facturacion);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(api['getFacturacion']).toHaveBeenCalledWith(mesAnterior(new Date()));
    expect(el.textContent).toContain('abierto');
    expect(el.textContent).toContain('$2.78');
    expect(el.textContent).toContain('$1.20');
    expect(el.textContent).toContain('Sin tarifa');
    expect(el.textContent).toContain('Consumidos en SW');

    const csv = el.querySelector(
      '[aria-label="Descargar el detalle de acme (CSV)"]',
    ) as HTMLButtonElement;
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined);
    Object.assign(URL, {
      createObjectURL: vi.fn().mockReturnValue('blob:y'),
      revokeObjectURL: vi.fn(),
    });
    csv.click();
    await settle(f);
    expect(api['detalleFacturable']).toHaveBeenCalledWith(mesAnterior(new Date()), 'acme');

    clickButton(el, 'Cerrar el mes');
    await settle(f);
    expect(api['cerrarPeriodo']).not.toHaveBeenCalled();
    expect(el.textContent).toContain('No se puede deshacer');
    api['getFacturacion'].mockResolvedValue(
      estado({
        cierre: { cerrado_at: '2026-12-08T14:05:00Z', actor: 'console/x', sha256: 'f'.repeat(64) },
      }),
    );
    clickButton(el, 'Sí, cerrar');
    await settle(f);
    expect(api['cerrarPeriodo']).toHaveBeenCalledTimes(1);
    expect(el.textContent).toContain('cerrado');
    expect(el.textContent).toContain('f'.repeat(64));
    expect(el.textContent).not.toContain('Cerrar el mes');
  });

  it('facturación: diferencias tras el cierre, cambio de mes y error al cerrar', async () => {
    api['getFacturacion'].mockResolvedValue(
      estado({
        cierre: { cerrado_at: '2026-12-01T10:00:00Z', actor: 'console/x', sha256: 'a'.repeat(64) },
        diferencias: ['acme: 2 timbres al cierre, 3 hoy'],
      }),
    );
    const f = TestBed.createComponent(Facturacion);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(el.textContent).toContain('2 timbres al cierre, 3 hoy');

    const mes = el.querySelector('#f-periodo') as HTMLInputElement;
    mes.value = 'noviembre';
    mes.dispatchEvent(new Event('change'));
    mes.value = '2026-10';
    mes.dispatchEvent(new Event('change'));
    await settle(f);
    expect(api['getFacturacion']).toHaveBeenLastCalledWith('2026-10');
    expect(api['getFacturacion']).not.toHaveBeenCalledWith('noviembre');

    api['getFacturacion'].mockResolvedValue(estado());
    mes.value = '2026-09';
    mes.dispatchEvent(new Event('change'));
    await settle(f);
    api['cerrarPeriodo'].mockRejectedValue(
      new ApiError(409, 'conflict', 'periodo_cerrado', 'El mes 2026-09 ya está cerrado'),
    );
    clickButton(el, 'Cerrar el mes');
    await settle(f);
    clickButton(el, 'Sí, cerrar');
    await settle(f);
    expect(el.textContent).toContain('ya está cerrado');

    api['detalleFacturable'].mockRejectedValue(
      new ApiError(422, 'validation', 'detalle_muy_grande', 'El detalle excede 25000 timbres'),
    );
    (
      el.querySelector('[aria-label="Descargar el detalle de acme (CSV)"]') as HTMLButtonElement
    ).click();
    await settle(f);
    expect(el.textContent).toContain('excede 25000');
  });

  it('tarifas del tenant: sin tarifa, validación y alta', async () => {
    const f = TestBed.createComponent(TenantTarifas);
    f.componentRef.setInput('tenantId', 'acme');
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(el.textContent).toContain('Sin tarifa');

    typeInto(el, '#tf-precio', '1,20');
    submitForm(el);
    await settle(f);
    expect(api['setTarifa']).not.toHaveBeenCalled();
    expect(el.textContent).toContain('hasta 6 decimales');

    api['listTarifas'].mockResolvedValue({
      items: [
        {
          tenant_id: 'acme',
          vigente_desde: '2026-12',
          precio_unitario: '1.200000',
          iva_tasa: '0.160000',
          actor: 'console/x',
          created_at: '2026-12-08T14:00:00Z',
        },
      ],
    });
    typeInto(el, '#tf-desde', '2026-12');
    typeInto(el, '#tf-precio', ' 1.20 ');
    typeInto(el, '#tf-precio', '1.20');
    submitForm(el);
    await settle(f);
    expect(api['setTarifa']).toHaveBeenCalledWith('acme', {
      vigente_desde: '2026-12',
      precio_unitario: '1.20',
      iva_tasa: '0.16',
    });
    expect(el.textContent).toContain('Tarifa guardada');
    expect(el.textContent).toContain('$1.20');
    expect(el.textContent).toContain('16 %');

    api['setTarifa'].mockRejectedValue(
      new ApiError(409, 'conflict', 'periodo_cerrado', 'El mes 2026-11 ya está cerrado'),
    );
    submitForm(el);
    await settle(f);
    expect(el.textContent).toContain('ya está cerrado');
  });
});
