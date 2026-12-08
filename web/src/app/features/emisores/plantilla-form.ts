import {
  applyEach,
  maxLength,
  pattern,
  required,
  validate,
  type SchemaPathTree,
} from '@angular/forms/signals';

import type { Impuesto, PlantillaCreate } from '../../core/api/models';
import { orNull } from '../../shared/text';

export interface ImpuestoModel {
  tipo: Impuesto['tipo'];
  impuesto: Impuesto['impuesto'];
  tipo_factor: Impuesto['tipo_factor'];
  tasa_o_cuota: string;
}

export interface PlantillaModel {
  clave: string;
  clave_prod_serv: string;
  clave_unidad: string;
  unidad: string;
  descripcion: string;
  objeto_imp: string;
  impuestos: ImpuestoModel[];
}

export function iva16(): ImpuestoModel {
  return { tipo: 'traslado', impuesto: '002', tipo_factor: 'Tasa', tasa_o_cuota: '0.160000' };
}

export function emptyPlantilla(): PlantillaModel {
  return {
    clave: '',
    clave_prod_serv: '',
    clave_unidad: '',
    unidad: '',
    descripcion: '',
    objeto_imp: '02',
    impuestos: [iva16()],
  };
}

export function toPlantilla(m: PlantillaModel): PlantillaCreate {
  return {
    clave: m.clave.trim(),
    clave_prod_serv: m.clave_prod_serv.trim(),
    clave_unidad: m.clave_unidad.trim().toUpperCase(),
    unidad: orNull(m.unidad),
    descripcion: m.descripcion.trim(),
    objeto_imp: m.objeto_imp,
    // Exento no lleva tasa
    impuestos: m.impuestos.map((i) => ({
      ...i,
      tasa_o_cuota: i.tipo_factor === 'Exento' ? null : orNull(i.tasa_o_cuota),
    })),
  };
}

export function plantillaSchema(p: SchemaPathTree<PlantillaModel>): void {
  required(p.clave, { message: 'Escribe la clave' });
  pattern(p.clave, /^[a-z0-9-]{1,40}$/, { message: '1 a 40: minúsculas, números y guiones' });
  required(p.clave_prod_serv, { message: 'Clave del catálogo c_ClaveProdServ' });
  pattern(p.clave_prod_serv, /^\d{8}$/, { message: '8 dígitos' });
  required(p.clave_unidad, { message: 'Clave del catálogo c_ClaveUnidad' });
  maxLength(p.unidad, 20, { message: 'Máximo 20 caracteres' });
  required(p.descripcion, { message: 'Escribe la descripción' });
  maxLength(p.descripcion, 1000, { message: 'Máximo 1000 caracteres' });
  applyEach(p.impuestos, (i) => {
    validate(i.tasa_o_cuota, ({ value, valueOf }) => {
      if (valueOf(i.tipo_factor) === 'Exento') return undefined;
      return /^\d+\.\d{6}$/.test(value())
        ? undefined
        : { kind: 'tasa', message: 'Seis decimales, por ejemplo 0.160000' };
    });
  });
}
