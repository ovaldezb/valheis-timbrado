import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import {
  CSD,
  CSD_2055,
  CSD_OTRO,
  CSD_VENCIDO,
  FIEL,
  archivoCer,
  bytesDe,
} from '../../testing/certificados';
import { FakeAuthGateway, settle, submitForm, typeInto } from '../../testing/fakes';
import { AdminApi } from '../core/api/admin-api';
import type { Conteo, Emisor, Reporte } from '../core/api/models';
import { AuthGateway } from '../core/auth/auth-gateway';
import { Ayuda } from './ayuda';
import { leerCer } from './certificado';
import { cambio, cambioDeExito, enPalabras, exito, reporteCsv, ultimosDias } from './comparar';
import { Comparativo } from './comparativo';
import { CsdCarga } from './csd-carga';
import { Sello } from './sello';
import { plazo, porUrgencia, vigencia } from './vigencia';

const DIA = 86_400_000;
const AHORA = Date.parse('2026-12-12T18:00:00Z');
const cert = (dias: number, numero = '1') => ({
  numero,
  valido_desde: new Date(AHORA + (dias - 100) * DIA).toISOString(),
  valido_hasta: new Date(AHORA + dias * DIA).toISOString(),
});
const c = (solicitudes: number, timbrados: number): Conteo => ({
  solicitudes,
  timbrados,
  fallos: solicitudes - timbrados,
});

describe('leerCer', () => {
  it('lee de un .cer del SAT de quién es, su número y su vigencia', () => {
    expect(leerCer(bytesDe(CSD))).toEqual({
      rfc: 'EKU9003173C9',
      nombre: 'ESCUELA KEMPER URGATE',
      numero: '30001000000500003416',
      desde: new Date('2025-05-18T03:04:05Z'),
      hasta: new Date('2029-05-18T03:04:05Z'),
      esFiel: false,
    });
    expect(leerCer(bytesDe(FIEL))?.esFiel).toBe(true);
    // Desde 2050 la fecha viene en otro formato (GeneralizedTime)
    expect(leerCer(bytesDe(CSD_2055))?.hasta.getUTCFullYear()).toBe(2055);
  });

  it('con cualquier otra cosa devuelve null, sin lanzar', () => {
    const der = bytesDe(CSD);
    for (const b of [
      new Uint8Array(),
      new TextEncoder().encode('-----BEGIN CERTIFICATE-----'),
      new Uint8Array(400).fill(0xff),
      new Uint8Array(400).fill(0x30),
    ]) {
      expect(leerCer(b)).toBeNull();
    }
    // Cortado en cualquier punto
    for (let n = 0; n < der.length; n += 7) expect(leerCer(der.slice(0, n))).toBeNull();
  });
});

describe('vigencia', () => {
  it('cuenta el certificado que vence más tarde', () => {
    const v = vigencia([cert(-5, 'viejo'), cert(60, 'nuevo')], AHORA);
    expect([v.estado, v.cert?.numero, v.dias, v.avance]).toEqual(['vigente', 'nuevo', 60, 0.4]);
    expect(vigencia(undefined, AHORA).estado).toBe('sin');
    expect(vigencia([cert(30)], AHORA).estado).toBe('por_vencer');
    expect(vigencia([cert(31)], AHORA).estado).toBe('vigente');
    expect(vigencia([cert(0)], AHORA).estado).toBe('vencido');
  });

  it('lo dice con palabras', () => {
    const p = (d: number) => plazo(vigencia([cert(d)], AHORA));
    expect([p(12), p(1), p(0.5), p(-0.5), p(-1.5), p(-9.5)]).toEqual([
      'Vence en 12 días',
      'Vence en 1 día',
      'Vence hoy',
      'Venció hoy',
      'Venció hace 1 día',
      'Venció hace 9 días',
    ]);
    expect(plazo(vigencia([], AHORA))).toBe('Sin certificado');
  });

  it('ordena del que urge al que no y deja fuera los inactivos', () => {
    const e = (rfc: string, dias: number | null, active = true) =>
      ({ rfc, active, certificados: dias === null ? [] : [cert(dias)] }) as unknown as Emisor;
    const orden = porUrgencia(
      [e('VIGENTE', 900), e('SIN', null), e('PRONTO', 9), e('VENCIDO', -3), e('BAJA', -9, false)],
      AHORA,
    );
    expect(orden.map((x) => x.emisor.rfc)).toEqual(['VENCIDO', 'PRONTO', 'SIN', 'VIGENTE']);
  });
});

describe('comparar', () => {
  it('días completos de la Ciudad de México, sin hoy', () => {
    expect(ultimosDias(7, AHORA)).toEqual({
      from: '2026-12-05T06:00:00.000Z',
      to: '2026-12-12T06:00:00.000Z',
    });
    // A las 23:30 en México ya es otro día en UTC
    expect(ultimosDias(7, Date.parse('2026-12-13T05:30:00Z')).to).toBe('2026-12-12T06:00:00.000Z');
  });

  it('el cambio en palabras', () => {
    expect(enPalabras(cambio(112, 100))).toBe('12 % más');
    expect(enPalabras(cambio(97, 100))).toBe('3 % menos');
    expect(enPalabras(cambio(1000, 1001))).toBe('igual');
    expect(enPalabras(cambio(5, 0))).toBeNull();
    expect(exito(c(0, 0))).toBeNull();
  });

  it('el éxito solo cambió si no lo explica el azar', () => {
    // Los mismos puntos con pocas solicitudes no dicen nada
    expect(cambioDeExito(c(20, 18), c(20, 19))).toEqual({
      puntos: expect.closeTo(-5),
      significativo: false,
    });
    expect(cambioDeExito(c(2000, 1800), c(2000, 1900))?.significativo).toBe(true);
    expect(cambioDeExito(c(10, 10), c(10, 10))?.significativo).toBe(false);
    expect(cambioDeExito(c(0, 0), c(10, 10))).toBeNull();
  });

  it('el CSV no deja pasar fórmulas ni rompe celdas', () => {
    const r: Reporte = {
      desde: 'a',
      hasta: 'b',
      anterior_desde: 'z',
      actual: c(3, 2),
      anterior: c(1, 1),
      por_tipo: [{ clave: 'ingreso', actual: c(3, 2), anterior: c(1, 1) }],
      por_emisor: [],
      por_tenant: [{ clave: '=CMD()', actual: c(1, 1), anterior: c(0, 0) }],
      errores: [
        {
          codigo: 'x',
          responsable: 'cliente',
          mensaje: 'Dice "no", y ya',
          cantidad: 1,
          ultimo_at: '',
        },
      ],
    };
    const csv = reporteCsv(r);
    expect(csv.startsWith('﻿')).toBe(true);
    expect(csv).toContain("\r\ncliente,'=CMD(),1,1,0,0,0,0\r\n");
    expect(csv).toContain('"Dice ""no"", y ya"');
  });

  it('la tabla comparativa se lee sin la barra', async () => {
    const f = TestBed.createComponent(Comparativo);
    f.componentRef.setInput('titulo', 'Por RFC');
    f.componentRef.setInput('columna', 'RFC');
    f.componentRef.setInput('renglones', [
      { clave: 'A', actual: c(200, 150), anterior: c(100, 100) },
      { clave: 'B', actual: c(5, 5), anterior: c(0, 0) },
      { clave: '', actual: c(0, 0), anterior: c(4, 4) },
    ]);
    f.componentRef.setInput('nombres', new Map([['A', 'Alfa']]));
    await settle(f);
    const filas = [...(f.nativeElement as HTMLElement).querySelectorAll('tbody tr')].map((tr) =>
      [...tr.children].map((x) => x.textContent?.replace(/\s+/g, ' ').trim()).join('|'),
    );
    expect(filas).toEqual([
      'Alfa||150 50 % más|100|75 %',
      'B||5 nuevo|0|100 %',
      'Sin identificar||0 100 % menos|4|—',
    ]);
  });
});

describe('Sello', () => {
  it('el anillo reparte los pasos o la vida que queda', async () => {
    const f = TestBed.createComponent(Sello);
    f.componentRef.setInput('de', 6);
    f.componentRef.setInput('avance', 2);
    await settle(f);
    const el: HTMLElement = f.nativeElement;
    expect(el.getAttribute('aria-hidden')).toBe('true');
    const arcos = () => [...el.querySelectorAll('circle[stroke-dasharray]')];
    expect(arcos().length).toBe(6);
    expect(arcos().filter((x) => !x.classList.contains('opacity-20')).length).toBe(2);
    f.componentRef.setInput('de', 0);
    f.componentRef.setInput('avance', 7);
    await settle(f);
    const [vuelta] = arcos()[0].getAttribute('stroke-dasharray')!.split(' ');
    // Nunca pasa de la vuelta completa
    expect(arcos()[1].getAttribute('stroke-dasharray')!.split(' ')[0]).toBe(vuelta);
  });
});

@Component({
  imports: [Ayuda],
  template: `<app-ayuda termino="la tendencia">Es una regresión.</app-ayuda>`,
})
class ConAyuda {}

describe('Ayuda', () => {
  it('se abre con el foco, se cierra con Escape y se anuncia', async () => {
    const abrir = vi.fn();
    const cerrar = vi.fn();
    Object.assign(HTMLElement.prototype, { showPopover: abrir, hidePopover: cerrar });
    const f = TestBed.createComponent(ConAyuda);
    await settle(f);
    const boton = (f.nativeElement as HTMLElement).querySelector('button')!;
    const globo =
      document.getElementById(boton.getAttribute('aria-describedby')!) ??
      (f.nativeElement as HTMLElement).querySelector('[role=tooltip]')!;
    expect(boton.getAttribute('aria-label')).toBe('Qué significa la tendencia');
    expect(globo.textContent).toBe('Es una regresión.');
    boton.dispatchEvent(new Event('focus'));
    expect(abrir).toHaveBeenCalledTimes(1);
    boton.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(cerrar).toHaveBeenCalledTimes(1);
  });
});

describe('CsdCarga', () => {
  const uploadCsd = vi.fn();
  const recibido = signal<unknown>(null);

  async function render() {
    const f = TestBed.createComponent(CsdCarga);
    f.componentRef.setInput('rfc', 'EKU9003173C9');
    f.componentInstance.cargado.subscribe((x) => recibido.set(x));
    await settle(f);
    return { f, el: f.nativeElement as HTMLElement };
  }
  function elegir(el: HTMLElement, id: string, file: File) {
    const input = el.querySelector<HTMLInputElement>(id)!;
    Object.defineProperty(input, 'files', {
      value: { item: () => file, length: 1 },
      configurable: true,
    });
    input.dispatchEvent(new Event('change'));
  }

  beforeEach(() => {
    uploadCsd.mockReset();
    recibido.set(null);
    TestBed.configureTestingModule({
      providers: [
        { provide: AdminApi, useValue: { uploadCsd } },
        { provide: AuthGateway, useValue: new FakeAuthGateway() },
      ],
    });
  });

  it.each([
    ['de otro RFC', CSD_OTRO, 'Es de otro RFC: aquí va el de EKU9003173C9'],
    ['e.firma', FIEL, 'Es una e.firma, no un certificado de sello digital'],
    ['vencido', CSD_VENCIDO, 'Este certificado ya venció'],
  ])('avisa antes de enviar nada: %s', async (_, b64, aviso) => {
    const { f, el } = await render();
    elegir(el, '#cer', archivoCer(b64));
    await vi.waitFor(async () => {
      await settle(f);
      expect(el.querySelector('[role=status]')?.textContent).toContain(aviso);
    });
    expect(el.querySelector<HTMLButtonElement>('button[type=submit]')!.disabled).toBe(true);
    expect(uploadCsd).not.toHaveBeenCalled();
  });

  it('con el certificado correcto envía, avisa y olvida la llave', async () => {
    uploadCsd.mockResolvedValue({ numero: '30001000000500003416' });
    const { f, el } = await render();
    elegir(el, '#cer', archivoCer(CSD));
    elegir(el, '#key', new File(['llave'], 'sello.key'));
    await vi.waitFor(async () => {
      await settle(f);
      expect(el.textContent).toContain('Es el certificado correcto');
    });
    typeInto(el, '#pass', 'secreto');
    await settle(f); // como al teclear: se pinta antes de enviar, y así se comprueba que se borra
    expect(el.querySelector<HTMLInputElement>('#pass')!.value).toBe('secreto');
    submitForm(el);
    await vi.waitFor(() => expect(recibido()).toEqual({ numero: '30001000000500003416' }));
    await settle(f);
    expect(uploadCsd).toHaveBeenCalledWith('EKU9003173C9', {
      cer_base64: CSD,
      key_base64: btoa('llave'),
      password: 'secreto',
    });
    expect(el.querySelector<HTMLInputElement>('#pass')!.value).toBe('');
    expect(el.textContent).not.toContain('sello.key');
  });

  it('un .cer que no se puede leer aquí no se bloquea: decide la API', async () => {
    const { f, el } = await render();
    elegir(el, '#cer', new File(['raro'], 'raro.cer'));
    await settle(f);
    expect(el.querySelector('[role=status]')).toBeNull();
    expect(el.querySelector<HTMLButtonElement>('button[type=submit]')!.disabled).toBe(false);
  });
});
