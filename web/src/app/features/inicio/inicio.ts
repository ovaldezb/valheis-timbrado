import { DatePipe, DecimalPipe } from '@angular/common';
import { Component, computed, inject, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { AdminApi } from '../../core/api/admin-api';
import type { PuntoTendencia } from '../../core/api/models';
import { SesionStore } from '../../core/auth/sesion-store';
import { Ayuda } from '../../shared/ayuda';
import { Contador } from '../../shared/contador';
import { ErrorReporter } from '../../shared/error-reporter';
import { GraficaLinea, type PuntoLinea } from '../../shared/graficas/grafica-linea';
import {
  alcanceDelSaldo,
  cierreDelMes,
  desdeElInicio,
  modelo,
  rumbo,
  ultimos,
} from '../../shared/graficas/pronostico';
import type { Regresion } from '../../shared/graficas/regresion';
import { todas } from '../../shared/pager';
import { ProblemBox } from '../../shared/problem-box';
import { Sello } from '../../shared/sello';
import { plazo, porUrgencia } from '../../shared/vigencia';

const SEMANAS = [4, 12] as const;
const DIA_MS = 86_400_000;

interface Lectura {
  readonly icono: string;
  readonly titulo: string;
  readonly texto: string;
}

@Component({
  selector: 'app-inicio',
  imports: [Ayuda, Contador, DatePipe, DecimalPipe, GraficaLinea, RouterLink, ProblemBox, Sello],
  templateUrl: './inicio.html',
})
export class Inicio {
  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);

  protected readonly sesion = inject(SesionStore);

  protected readonly saldo = resource({
    params: () => (this.sesion.puede('saldo.ver') ? true : undefined),
    loader: () => this.api.getSaldo(),
  });
  protected readonly problem = this.errors.watch(this.saldo.error);

  private readonly emisores = resource({ loader: () => todas((q) => this.api.listEmisores(q)) });
  protected readonly emisoresProblem = this.errors.watch(this.emisores.error);
  /** Del CSD que urge renovar al que no. */
  protected readonly csds = computed(() =>
    this.emisores.hasValue() ? porUrgencia(this.emisores.value(), Date.now()) : null,
  );
  protected readonly urgentes = computed(
    () => this.csds()?.filter((c) => c.estado !== 'vigente') ?? [],
  );
  protected readonly plazo = plazo;

  /** Siempre 12 semanas: cambiar el periodo no vuelve a pedir datos. */
  protected readonly serie = resource({
    loader: () => {
      const to = new Date();
      const from = new Date(to.getTime() - 12 * 7 * DIA_MS);
      return this.api.getTendencia(from.toISOString(), to.toISOString(), 'dia');
    },
  });
  protected readonly serieProblem = this.errors.watch(this.serie.error);

  protected readonly redondo = Math.round;
  protected readonly opciones = SEMANAS;
  protected readonly semanas = signal<(typeof SEMANAS)[number]>(4);

  private readonly todos = computed(() =>
    this.serie.hasValue() ? desdeElInicio(this.serie.value().puntos) : [],
  );
  private readonly visibles = computed(() => ultimos(this.todos(), this.semanas() * 7));
  protected readonly vacia = computed(() => this.serie.hasValue() && this.todos().length === 0);

  protected readonly timbres = computed(() => {
    const ps = this.visibles();
    const m = modelo(ps, (p) => p.timbrados);
    return {
      puntos: ps.map((p): PuntoLinea => ({ ...p, valor: p.timbrados })),
      modelo: m,
      lectura: lectura(
        m,
        (n) => `En promedio, ${entero(n)} timbres por día.`,
        (n) => `${entero(n)} timbres diarios cada semana`,
      ),
      cierre: m && cierreDelMes(this.todos(), ps, m),
    };
  });
  /**
   * Porcentaje y no cantidad: si se timbra más también hay más fallos, y eso no es un problema. Un día
   * sin solicitudes no tiene porcentaje.
   */
  protected readonly fallos = computed(() =>
    this.vigilar(
      (p) => (p.solicitudes ? (p.fallos / p.solicitudes) * 100 : null),
      (n) => `En un día promedio falla el ${decimal(n)} % de las solicitudes.`,
      (n) => `${decimal(n)} puntos por semana`,
    ),
  );
  protected readonly latencia = computed(() =>
    this.vigilar(
      (p) => p.latencia_p95_ms,
      (n) => `En promedio, ${entero(n)} ms.`,
      (n) => `${entero(n)} ms por semana`,
    ),
  );
  protected readonly porcentaje = (n: number) => `${decimal(n)} %`;
  protected readonly milisegundos = (n: number) => Math.round(n).toLocaleString('es-MX');

  /** Hasta cuándo alcanza el saldo al ritmo proyectado. */
  protected readonly alcance = computed(() => {
    const m = this.timbres().modelo;
    if (!this.saldo.hasValue() || !m || m.mediaY === 0) return null;
    const s = this.saldo.value();
    return s.ilimitado ? null : { dia: alcanceDelSaldo(s.timbres_disponibles, this.visibles(), m) };
  });

  /** Medidas en las que subir es mala señal. */
  private vigilar(
    medida: (p: PuntoTendencia) => number | null,
    nivel: (n: number) => string,
    cambio: (n: number) => string,
  ) {
    const ps = this.visibles();
    const m = modelo(ps, medida);
    return {
      puntos: ps.map((p): PuntoLinea => ({ ...p, valor: medida(p) })),
      modelo: m,
      lectura: lectura(m, nivel, cambio),
      alerta: !!m && rumbo(m) === 'alza',
    };
  }

  protected actualizar(): void {
    this.saldo.reload();
    this.serie.reload();
    this.emisores.reload();
  }
}

/**
 * La tendencia en una frase: `nivel` la describe cuando es estable y `cambio` recibe cuánto se mueve
 * por semana (por día casi siempre es una fracción).
 */
function lectura(
  m: Regresion | null,
  nivel: (n: number) => string,
  cambio: (n: number) => string,
): Lectura {
  if (!m) {
    return { icono: 'ri-time-line', titulo: 'Faltan días para ver una tendencia', texto: '' };
  }
  const semanal = Math.abs(m.pendiente) * 7;
  switch (rumbo(m)) {
    case 'estable':
      return {
        icono: 'ri-arrow-right-line',
        titulo: 'Sin tendencia clara',
        texto: nivel(m.mediaY),
      };
    case 'alza':
      return {
        icono: 'ri-arrow-right-up-line',
        titulo: 'Al alza',
        texto: `Sube ${cambio(semanal)}.`,
      };
    case 'baja':
      return {
        icono: 'ri-arrow-right-down-line',
        titulo: 'A la baja',
        texto: `Baja ${cambio(semanal)}.`,
      };
  }
}

function entero(n: number): string {
  return n < 10 ? decimal(n) : Math.round(n).toLocaleString('es-MX');
}
function decimal(n: number): string {
  return n.toLocaleString('es-MX', { maximumFractionDigits: 1 });
}
