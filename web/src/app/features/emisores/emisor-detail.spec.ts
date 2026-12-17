import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { FakeAuthGateway, clickButton, settle, submitForm, typeInto } from '../../../testing/fakes';
import { SUPER, entrarComo, CLIENTE } from '../../../testing/sesion';
import { AdminApi } from '../../core/api/admin-api';
import { ApiError } from '../../core/api/api-error';
import type { Emisor, Plantilla } from '../../core/api/models';
import { AuthGateway } from '../../core/auth/auth-gateway';
import { EmisorDetail } from './emisor-detail';

const EMISOR: Emisor = {
  rfc: 'EKU9003173C9',
  persona: 'moral',
  nombre: 'ESCUELA KEMPER URGATE',
  regimen_fiscal: '601',
  codigo_postal: '42501',
  series: { ingreso: 'FA' },
  active: true,
  completitud: {
    ingreso: { completo: false, motivos: ['sin_csd'] },
    pago: { completo: false, motivos: ['sin_serie'] },
  },
  advertencias: ['csd_por_vencer'],
  version: 3,
};
const PLANTILLA: Plantilla = {
  rfc: EMISOR.rfc,
  clave: 'consultoria',
  clave_prod_serv: '80101500',
  clave_unidad: 'E48',
  descripcion: 'Consultoría',
  objeto_imp: '02',
  impuestos: [{ tipo: 'traslado', impuesto: '002', tipo_factor: 'Tasa', tasa_o_cuota: '0.160000' }],
  active: true,
  version: 1,
};

// Formularios en el orden de la página
const DATOS = 0;
const CSD = 1;
const FOLIO = 2;
const PLANTILLA_FORM = 3;

describe('EmisorDetail', () => {
  let api: Record<string, ReturnType<typeof vi.fn>>;

  async function render(yo = SUPER) {
    await entrarComo(yo);
    const f = TestBed.createComponent(EmisorDetail);
    f.componentRef.setInput('rfc', EMISOR.rfc);
    await settle(f);
    return { f, el: f.nativeElement as HTMLElement };
  }

  function pickFile(el: HTMLElement, id: string, content: string): void {
    const input = el.querySelector<HTMLInputElement>(id)!;
    const file = new File([content], id === '#cer' ? 'a.cer' : 'a.key');
    Object.defineProperty(input, 'files', { value: { item: () => file, length: 1 } });
    input.dispatchEvent(new Event('change'));
  }

  beforeEach(() => {
    api = {
      getEmisor: vi.fn().mockResolvedValue(EMISOR),
      listCsd: vi.fn().mockResolvedValue({
        items: [
          {
            numero: '30001000000500003416',
            valido_desde: '2023-05-18T00:00:00Z',
            valido_hasta: '2027-05-18T00:00:00Z',
            activo: true,
          },
        ],
      }),
      listSeries: vi
        .fn()
        .mockResolvedValue({ items: [{ serie: 'FA', siguiente: 10, asignados: 9 }] }),
      listPlantillas: vi.fn().mockResolvedValue({ items: [PLANTILLA] }),
      uploadCsd: vi.fn().mockResolvedValue({}),
      disableCsd: vi.fn().mockResolvedValue(undefined),
      updateEmisor: vi.fn().mockResolvedValue({ ...EMISOR, version: 4 }),
      setFolioInicial: vi.fn().mockResolvedValue({}),
      createPlantilla: vi.fn().mockResolvedValue(PLANTILLA),
      updatePlantilla: vi.fn().mockResolvedValue(PLANTILLA),
    };
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: AdminApi, useValue: api },
        { provide: AuthGateway, useValue: new FakeAuthGateway() },
      ],
    });
  });

  it('el administrador del cliente ve la ficha y renueva el CSD, sin poder editar', async () => {
    const { f, el } = await render(CLIENTE);
    expect(el.textContent).toContain('ESCUELA KEMPER URGATE');
    expect(el.querySelector('#d-nombre')).toBeNull();
    expect(el.querySelector('#f-serie')).toBeNull();
    expect(el.querySelector('#p-clave')).toBeNull();
    expect(el.textContent).not.toContain('Desactivar');
    pickFile(el, '#cer', 'CER');
    pickFile(el, '#key', 'KEY');
    typeInto(el, '#pass', 'secreto');
    submitForm(el);
    await vi.waitFor(() => expect(api['uploadCsd']).toHaveBeenCalledTimes(1));
    await settle(f);
  });

  it('explica qué falta por tipo de documento', async () => {
    const { el } = await render();
    expect(el.textContent).toContain('Sin CSD');
    expect(el.textContent).toContain('Sin serie asignada');
    expect(el.textContent).toContain('El CSD vence pronto');
  });

  it('carga el CSD en base64 y nunca conserva la contraseña', async () => {
    api['uploadCsd'].mockRejectedValueOnce(
      new ApiError(422, 'pac', 'csd_invalido', 'SW rechazó el CSD'),
    );
    const { f, el } = await render();
    submitForm(el, CSD);
    await settle(f);
    expect(api['uploadCsd']).not.toHaveBeenCalled();

    pickFile(el, '#cer', 'CER');
    pickFile(el, '#key', 'KEY');
    typeInto(el, '#pass', 'secreto');
    await settle(f); // como al teclear: se pinta antes de enviar, y así se comprueba que se borra
    expect(el.querySelector<HTMLInputElement>('#pass')!.value).toBe('secreto');
    submitForm(el, CSD);
    // FileReader es asíncrono: se espera a la llamada y a que termine el render
    await vi.waitFor(() => expect(api['uploadCsd']).toHaveBeenCalled());
    await vi.waitFor(() => expect(el.textContent).toContain('SW rechazó el CSD'));
    await settle(f);
    expect(api['uploadCsd']).toHaveBeenCalledWith(EMISOR.rfc, {
      cer_base64: btoa('CER'),
      key_base64: btoa('KEY'),
      password: 'secreto',
    });
    expect(el.textContent).toContain('SW rechazó el CSD');
    expect(el.querySelector<HTMLInputElement>('#pass')!.value).toBe('');
  });

  it('guarda datos con la versión y series vacías como null', async () => {
    const { f, el } = await render();
    typeInto(el, '#d-serie-pago', 'RP');
    submitForm(el, DATOS);
    await settle(f);
    expect(api['updateEmisor']).toHaveBeenCalledWith(EMISOR.rfc, {
      version: 3,
      nombre: 'ESCUELA KEMPER URGATE',
      regimen_fiscal: '601',
      codigo_postal: '42501',
      registro_patronal: null,
      series: {
        ingreso_carta_porte: null,
        traslado_carta_porte: null,
        ingreso: 'FA',
        pago: 'RP',
        egreso: null,
        nomina: null,
      },
      active: true,
    });
    expect(el.textContent).toContain('Datos guardados.');
  });

  it('desactivar un CSD pide confirmación', async () => {
    const { f, el } = await render();
    clickButton(el, 'Desactivar');
    await settle(f);
    expect(api['disableCsd']).not.toHaveBeenCalled();
    clickButton(el, 'Sí, desactivar');
    await settle(f);
    expect(api['disableCsd']).toHaveBeenCalledWith(EMISOR.rfc, '30001000000500003416');
  });

  it('fija el folio inicial de una serie', async () => {
    const { f, el } = await render();
    typeInto(el, '#f-serie', 'FA');
    typeInto(el, '#f-folio', '1500');
    submitForm(el, FOLIO);
    await settle(f);
    expect(api['setFolioInicial']).toHaveBeenCalledWith(EMISOR.rfc, 'FA', 1500);
  });

  it('crea una plantilla y edita otra sin cambiar su clave', async () => {
    const { f, el } = await render();
    typeInto(el, '#p-clave', 'renta');
    typeInto(el, '#p-desc', 'Renta mensual');
    typeInto(el, '#p-ps', '80131500');
    typeInto(el, '#p-cu', 'e48');
    submitForm(el, PLANTILLA_FORM);
    await settle(f);
    expect(api['createPlantilla']).toHaveBeenCalledWith(
      EMISOR.rfc,
      expect.objectContaining({ clave: 'renta', clave_unidad: 'E48' }),
    );

    clickButton(el, 'Editar');
    await settle(f);
    expect(el.querySelector<HTMLInputElement>('#p-clave')!.readOnly).toBe(true);
    typeInto(el, '#p-desc', 'Consultoría fiscal');
    submitForm(el, PLANTILLA_FORM);
    await settle(f);
    const [rfc, clave, body] = api['updatePlantilla'].mock.calls[0];
    expect([rfc, clave, body.version, body.descripcion, 'clave' in body]).toEqual([
      EMISOR.rfc,
      'consultoria',
      1,
      'Consultoría fiscal',
      false,
    ]);
  });

  it('una tasa sin seis decimales no se envía', async () => {
    const { f, el } = await render();
    typeInto(el, '#p-clave', 'renta');
    typeInto(el, '#p-desc', 'Renta');
    typeInto(el, '#p-ps', '80131500');
    typeInto(el, '#p-cu', 'E48');
    typeInto(el, '#i-tasa-0', '0.16');
    submitForm(el, PLANTILLA_FORM);
    await settle(f);
    expect(api['createPlantilla']).not.toHaveBeenCalled();
    expect(el.textContent).toContain('Seis decimales');
  });
});
