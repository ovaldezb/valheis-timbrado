import { toIso } from '../features/auditoria/auditoria';
import { emptyEmisor, fromEmisor, toSeries } from '../features/emisores/emisor-form';
import { emptyPlantilla, toPlantilla } from '../features/emisores/plantilla-form';
import type { Emisor } from '../core/api/models';
import { orNull, rfcList } from './text';

describe('texto', () => {
  it('rfcList normaliza, separa y quita repetidos', () => {
    expect(rfcList(' eku9003173c9, EKU9003173C9 ;xia190128j61\n')).toEqual([
      'EKU9003173C9',
      'XIA190128J61',
    ]);
    expect(rfcList('  ')).toEqual([]);
  });
  it('orNull', () => {
    expect([orNull('  '), orNull(' 601 ')]).toEqual([null, '601']);
  });
});

describe('formularios de emisor', () => {
  it('series vacías se mandan como null', () => {
    const m = emptyEmisor().series;
    m.ingreso = 'FA';
    expect(toSeries(m)).toEqual({
      ingreso_carta_porte: null,
      traslado_carta_porte: null,
      ingreso: 'FA',
      pago: null,
      egreso: null,
      nomina: null,
    });
  });
  it('fromEmisor llena con texto vacío lo que falta', () => {
    const e = {
      rfc: 'EKU9003173C9',
      nombre: 'X',
      codigo_postal: '42501',
      series: { pago: 'RP' },
      active: false,
    } as Emisor;
    const m = fromEmisor(e);
    expect([m.regimen_fiscal, m.series.pago, m.series.ingreso, m.active]).toEqual([
      '',
      'RP',
      '',
      false,
    ]);
  });
});

describe('formulario de plantilla', () => {
  it('exento va sin tasa; la unidad vacía es null', () => {
    const m = emptyPlantilla();
    m.clave = ' servicio ';
    m.clave_unidad = 'e48';
    m.impuestos = [
      { tipo: 'traslado', impuesto: '002', tipo_factor: 'Exento', tasa_o_cuota: '0.160000' },
    ];
    const p = toPlantilla(m);
    expect([p.clave, p.clave_unidad, p.unidad, p.impuestos[0].tasa_o_cuota]).toEqual([
      'servicio',
      'E48',
      null,
      null,
    ]);
  });
});

describe('auditoría', () => {
  it('toIso convierte la hora local a UTC', () => {
    expect(toIso('')).toBeUndefined();
    expect(toIso('no-fecha')).toBeUndefined();
    expect(toIso('2026-12-08T10:00')).toBe(new Date('2026-12-08T10:00').toISOString());
  });
});
