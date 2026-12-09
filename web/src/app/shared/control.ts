import type { Responsable } from '../core/api/models';

/** Cómo se presenta cada responsable de un fallo (spec 007): quién tiene que actuar. */
export const RESPONSABLES: readonly {
  readonly clave: Responsable;
  readonly nombre: string;
  readonly icono: string;
  readonly badge: string;
  readonly quien: string;
}[] = [
  {
    clave: 'cliente',
    nombre: 'Cliente',
    icono: 'ri-user-line',
    badge: 'badge-info',
    quien: 'Datos inválidos o rechazos del SAT: los corrige el integrador.',
  },
  {
    clave: 'configuracion',
    nombre: 'Configuración',
    icono: 'ri-settings-3-line',
    badge: 'badge-warning',
    quien: 'Emisor incompleto, sin permiso o credenciales del PAC: lo resuelve un operador.',
  },
  {
    clave: 'pac',
    nombre: 'PAC',
    icono: 'ri-cloud-off-line',
    badge: 'badge-secondary',
    quien: 'SW no respondió o no confirmó: se escala con el proveedor.',
  },
  {
    clave: 'plataforma',
    nombre: 'Plataforma',
    icono: 'ri-server-line',
    badge: 'badge-error',
    quien: 'Falla nuestra (base, catálogos, almacenamiento): la atiende el equipo.',
  },
];

export function responsable(clave: string | undefined) {
  return RESPONSABLES.find((r) => r.clave === clave);
}

/** Pesos con dos decimales a partir de un decimal exacto en texto ("1234.5" → "$1,234.50"). */
export function pesos(v: string | undefined | null): string {
  if (v === undefined || v === null || v === '') return '—';
  const n = Number(v);
  if (!Number.isFinite(n)) return v;
  return n.toLocaleString('es-MX', { style: 'currency', currency: 'MXN' });
}

/** Precio unitario sin ceros sobrantes ("1.200000" → "$1.20"; "0.123400" → "$0.1234"). */
export function precio(v: string): string {
  const [ent, dec = ''] = v.split('.');
  const d = dec.replace(/0+$/, '').padEnd(2, '0');
  return `$${ent}.${d}`;
}

/** Tasa como porcentaje ("0.160000" → "16 %"). */
export function porcentaje(v: string): string {
  const n = Number(v) * 100;
  return `${Number.isFinite(n) ? Number(n.toFixed(4)) : v} %`;
}

/** AAAA-MM del mes anterior al de `ahora` (hora local del navegador). */
export function mesAnterior(ahora: Date): string {
  const d = new Date(ahora.getFullYear(), ahora.getMonth() - 1, 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
}

/** AAAA-MM del mes de `ahora`. */
export function mesActual(ahora: Date): string {
  return `${ahora.getFullYear()}-${String(ahora.getMonth() + 1).padStart(2, '0')}`;
}

/** Descarga un archivo generado en el navegador. */
export function descargar(blob: Blob, nombre: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = nombre;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 0);
}
