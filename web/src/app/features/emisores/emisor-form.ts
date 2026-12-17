import { maxLength, pattern, required, type SchemaPathTree } from '@angular/forms/signals';

import { TIPOS, type Emisor, type Series, type TipoDocumento } from '../../core/api/models';
import { orNull } from '../../shared/text';

/** Modelo de los formularios de alta y edición de emisor (todo texto, como en la pantalla). */
export interface EmisorModel {
  rfc: string;
  nombre: string;
  regimen_fiscal: string;
  codigo_postal: string;
  registro_patronal: string;
  series: Record<TipoDocumento, string>;
  active: boolean;
}

export const RFC = /^[A-ZÑ&]{3,4}[0-9]{6}[A-Z0-9]{3}$/;
const SERIE = /^[A-Za-z0-9]{0,25}$/;

export function emptyEmisor(): EmisorModel {
  return {
    rfc: '',
    nombre: '',
    regimen_fiscal: '',
    codigo_postal: '',
    registro_patronal: '',
    series: {
      ingreso_carta_porte: '',
      traslado_carta_porte: '',
      ingreso: '',
      pago: '',
      egreso: '',
      nomina: '',
    },
    active: true,
  };
}

export function fromEmisor(e: Emisor): EmisorModel {
  const series = emptyEmisor().series;
  for (const t of TIPOS) {
    series[t.clave] = e.series[t.clave] ?? '';
  }
  return {
    rfc: e.rfc,
    nombre: e.nombre,
    regimen_fiscal: e.regimen_fiscal ?? '',
    codigo_postal: e.codigo_postal,
    registro_patronal: e.registro_patronal ?? '',
    series,
    active: e.active,
  };
}

/** Series para el contrato: vacío = sin serie (null). */
export function toSeries(m: EmisorModel['series']): Series {
  const out: Series = {};
  for (const t of TIPOS) {
    out[t.clave] = orNull(m[t.clave]);
  }
  return out;
}

/** Reglas comunes; el RFC solo se valida al crear (no se edita). */
export function emisorSchema(p: SchemaPathTree<EmisorModel>, conRfc: boolean): void {
  if (conRfc) {
    required(p.rfc, { message: 'Escribe el RFC' });
    // Al guardar se pasa a mayúsculas: escribirlo en minúsculas no es un error
    pattern(p.rfc, new RegExp(RFC.source, 'iu'), { message: 'RFC no válido: revisa la homoclave' });
  }
  required(p.nombre, { message: 'Escribe el nombre o razón social' });
  maxLength(p.nombre, 254, { message: 'Máximo 254 caracteres' });
  pattern(p.regimen_fiscal, /^(\d{3})?$/, {
    message: 'Clave de 3 dígitos del catálogo c_RegimenFiscal',
  });
  required(p.codigo_postal, { message: 'Escribe el código postal' });
  pattern(p.codigo_postal, /^\d{5}$/, { message: '5 dígitos' });
  maxLength(p.registro_patronal, 20, { message: 'Máximo 20 caracteres' });
  for (const t of TIPOS) {
    pattern(p.series[t.clave], SERIE, { message: 'Letras y números, máximo 25' });
  }
}
