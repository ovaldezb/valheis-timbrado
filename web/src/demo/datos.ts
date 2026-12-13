import type { Evento, PuntoTendencia, ResumenOperacion, Tendencia } from '../app/core/api/models';

/** Datos inventados y deterministas para ver la consola sin AWS (`pnpm demo`). Nada es real. */

const HORA_MS = 3_600_000;
const DIA_MS = 24 * HORA_MS;
/** La Ciudad de México es UTC-6 todo el año. */
const CDMX_MS = 6 * HORA_MS;
const SEMANA = [0.12, 1, 1.12, 1.18, 1.1, 0.95, 0.3]; // domingo a sábado
const JORNADA = [0, 0, 0, 0, 0, 0, 1, 3, 7, 10, 11, 10, 8, 6, 8, 10, 9, 7, 5, 3, 2, 1, 0, 0];
const TOTAL_JORNADA = JORNADA.reduce((a, b) => a + b, 0);

/** Azar repetible: el mismo día siempre trae los mismos números. */
function azar(semilla: number): number {
  const x = Math.sin(semilla * 12.9898) * 43758.5453;
  return x - Math.floor(x);
}

function inicioDelDia(t: number): number {
  return Math.floor((t - CDMX_MS) / DIA_MS) * DIA_MS + CDMX_MS;
}

function porHora(hora: number, ahora: number): PuntoTendencia {
  const dia = inicioDelDia(hora);
  const n = dia / DIA_MS;
  const antiguedad = (inicioDelDia(ahora) - dia) / DIA_MS;
  const base = 260 * (1 - antiguedad / 160) * SEMANA[new Date(dia).getUTCDay()];
  const parte = JORNADA[Math.round((hora - dia) / HORA_MS)] / TOTAL_JORNADA;
  const transcurrido = Math.min(1, Math.max(0, (ahora - hora) / HORA_MS));
  const timbrados = Math.round(
    base * parte * (0.8 + 0.4 * azar(hora / HORA_MS)) * (0.92 + 0.16 * azar(n)) * transcurrido,
  );
  const fallos = Math.round(timbrados * 0.05 * azar(hora / HORA_MS + 0.5) * 2);
  return {
    inicio: new Date(hora).toISOString(),
    solicitudes: timbrados + fallos,
    timbrados,
    fallos,
    latencia_p95_ms:
      timbrados > 0
        ? Math.round(1500 + (84 - antiguedad) * 9 + 500 * azar(hora / HORA_MS + 0.2))
        : null,
    completo: hora + HORA_MS <= ahora,
  };
}

function juntar(ps: readonly PuntoTendencia[], inicio: number, completo: boolean): PuntoTendencia {
  const suma = (f: (p: PuntoTendencia) => number) => ps.reduce((a, p) => a + f(p), 0);
  const lat = ps.flatMap((p) => (p.latencia_p95_ms === null ? [] : [p.latencia_p95_ms]));
  return {
    inicio: new Date(inicio).toISOString(),
    solicitudes: suma((p) => p.solicitudes),
    timbrados: suma((p) => p.timbrados),
    fallos: suma((p) => p.fallos),
    latencia_p95_ms: lat.length ? Math.max(...lat) : null,
    completo,
  };
}

export function tendencia(from: number, to: number, por: 'dia' | 'hora'): Tendencia {
  const puntos: PuntoTendencia[] = [];
  if (por === 'hora') {
    for (let h = Math.floor(from / HORA_MS) * HORA_MS; h < to; h += HORA_MS)
      puntos.push(porHora(h, to));
  } else {
    for (let d = inicioDelDia(from); d < to; d += DIA_MS) {
      const horas = JORNADA.map((_, i) => d + i * HORA_MS).filter((h) => h < to);
      puntos.push(
        juntar(
          horas.map((h) => porHora(h, to)),
          d,
          d + DIA_MS <= to,
        ),
      );
    }
  }
  return {
    desde: puntos[0]?.inicio ?? new Date(from).toISOString(),
    hasta: new Date(to).toISOString(),
    por,
    puntos,
  };
}

export function resumen(from: number, to: number): ResumenOperacion {
  const t = juntar(tendencia(from, to, 'hora').puntos, from, true);
  const cliente = Math.round(t.fallos * 0.7);
  const pac = Math.round(t.fallos * 0.2);
  const ultimo = new Date(to - 40 * 60_000).toISOString();
  const grande = Math.round(t.timbrados * 0.64);
  return {
    desde: new Date(from).toISOString(),
    hasta: new Date(to).toISOString(),
    solicitudes: t.solicitudes,
    timbrados: t.timbrados,
    fallos: t.fallos,
    por_responsable: { cliente, pac, configuracion: t.fallos - cliente - pac },
    latencia_pac: { p50_ms: 940, p95_ms: 2310 },
    errores: [
      {
        codigo: 'total_no_cuadra',
        responsable: 'cliente',
        mensaje: 'El total no coincide con la suma de los conceptos',
        cantidad: cliente,
        ultimo_at: ultimo,
      },
      {
        codigo: 'pac_pending',
        responsable: 'pac',
        mensaje: 'El PAC no confirmó el timbrado',
        cantidad: pac,
        ultimo_at: ultimo,
      },
    ],
    por_tenant: [
      {
        tenant_id: 'transportes-demo',
        solicitudes: grande + cliente,
        timbrados: grande,
        fallos: cliente,
      },
      {
        tenant_id: 'comercio-demo',
        solicitudes: t.solicitudes - grande - cliente,
        timbrados: t.timbrados - grande,
        fallos: t.fallos - cliente,
      },
    ],
    cancelaciones: {
      solicitadas: Math.round(t.timbrados * 0.03),
      canceladas: Math.round(t.timbrados * 0.025),
      rechazadas: Math.round(t.timbrados * 0.002),
      pendientes: Math.round(t.timbrados * 0.003),
    },
  };
}

const CANCELACIONES = [
  ['cancelado', 'exito'],
  ['cancelacion_solicitada', 'exito'],
  ['cancelacion_rechazada', 'error'],
] as const;

export function eventos(ahora: number): Evento[] {
  const cancelaciones = CANCELACIONES.map(([evento, estatus], i): Evento => ({
    tenant_id: 'transportes-demo',
    operacion: 'cancelacion',
    evento,
    estatus,
    solicitada_at: new Date(ahora - (i * 41 + 9) * 60_000).toISOString(),
    rfc_emisor: 'EKU9003173C9',
    serie: 'DEMO',
    folio: 1150 - i,
    correlation_id: `demo-canc-${i}`,
    llave: `canc-DEMO-${1150 - i}`,
    token_last4: 'demo',
    responsable: estatus === 'error' ? 'cliente' : undefined,
    error:
      estatus === 'error'
        ? { codigo: 'cancelacion_rechazada', mensaje: 'El receptor rechazó la cancelación' }
        : undefined,
  }));
  return [...timbrados(ahora), ...cancelaciones].sort((a, b) =>
    b.solicitada_at.localeCompare(a.solicitada_at),
  );
}

function timbrados(ahora: number): Evento[] {
  return Array.from({ length: 12 }, (_, i): Evento => {
    const at = new Date(ahora - (i * 17 + 4) * 60_000).toISOString();
    const falla = i % 5 === 3;
    return {
      tenant_id: i % 3 ? 'transportes-demo' : 'comercio-demo',
      evento: falla ? 'rechazo_validacion' : 'timbrado',
      estatus: falla ? 'error' : 'exito',
      solicitada_at: at,
      timbrada_at: falla ? undefined : at,
      rfc_emisor: i % 3 ? 'EKU9003173C9' : 'IIA040805DZ4',
      tipo: 'ingreso',
      serie: 'DEMO',
      folio: 1200 - i,
      total: '1160.00',
      moneda: 'MXN',
      correlation_id: `demo-${i}`,
      llave: `ing-DEMO-${1200 - i}`,
      duracion_ms: 1180 + i * 13,
      token_last4: 'demo',
      responsable: falla ? 'cliente' : undefined,
      error: falla
        ? {
            codigo: 'total_no_cuadra',
            mensaje: 'El total no coincide con la suma de los conceptos',
          }
        : undefined,
    };
  });
}
