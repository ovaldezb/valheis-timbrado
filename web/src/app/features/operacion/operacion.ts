import { DatePipe, DecimalPipe, PercentPipe } from '@angular/common';
import { Component, computed, inject, resource, signal } from '@angular/core';
import { FormField, FormRoot, form } from '@angular/forms/signals';

import { AdminApi } from '../../core/api/admin-api';
import type {
  Evento,
  EventosQuery,
  Operacion as TipoOperacion,
  Responsable,
} from '../../core/api/models';
import { SesionStore } from '../../core/auth/sesion-store';
import { RESPONSABLES, responsable } from '../../shared/control';
import { Contador } from '../../shared/contador';
import { conservar } from '../../shared/conservar';
import { ErrorReporter } from '../../shared/error-reporter';
import { GraficaBarras } from '../../shared/graficas/grafica-barras';
import { Pager } from '../../shared/pager';
import { ProblemBox } from '../../shared/problem-box';
import { toIso } from '../auditoria/auditoria';

const VENTANAS = { '24h': 24, '7d': 24 * 7, '30d': 24 * 30 } as const;
type Ventana = keyof typeof VENTANAS;

@Component({
  selector: 'app-operacion',
  imports: [
    Contador,
    DatePipe,
    GraficaBarras,
    DecimalPipe,
    PercentPipe,
    FormField,
    FormRoot,
    ProblemBox,
  ],
  templateUrl: './operacion.html',
})
export class Operacion {
  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);

  protected readonly sesion = inject(SesionStore);
  protected readonly responsables = RESPONSABLES;
  protected readonly responsable = responsable;
  protected readonly ventanas: readonly { clave: Ventana; nombre: string }[] = [
    { clave: '24h', nombre: '24 horas' },
    { clave: '7d', nombre: '7 días' },
    { clave: '30d', nombre: '30 días' },
  ];
  protected readonly ventana = signal<Ventana>('24h');
  private readonly refresco = signal(0);

  protected readonly resumen = resource({
    params: () => ({ v: this.ventana(), n: this.refresco() }),
    loader: ({ params }) => {
      const to = new Date();
      const from = new Date(to.getTime() - VENTANAS[params.v] * 3_600_000);
      return this.api.getResumenOperacion(from.toISOString(), to.toISOString());
    },
  });
  protected readonly tablero = conservar(this.resumen);
  protected readonly resumenProblem = this.errors.watch(this.resumen.error);
  /** Las 24 horas se ven por hora; lo demás, por día. */
  protected readonly serie = resource({
    params: () => ({ v: this.ventana(), n: this.refresco() }),
    loader: ({ params }) => {
      const to = new Date();
      const from = new Date(to.getTime() - VENTANAS[params.v] * 3_600_000);
      const por = params.v === '24h' ? 'hora' : 'dia';
      return this.api.getTendencia(from.toISOString(), to.toISOString(), por);
    },
  });
  protected readonly ritmo = conservar(this.serie);
  protected readonly serieProblem = this.errors.watch(this.serie.error);
  protected readonly exito = computed(() => {
    const r = this.tablero();
    return r?.solicitudes ? r.timbrados / r.solicitudes : null;
  });

  protected readonly cancelaciones = computed(() => {
    const c = this.tablero()?.cancelaciones;
    if (!c || !(c.solicitadas + c.canceladas + c.rechazadas + c.pendientes)) return null;
    return [
      { nombre: 'Solicitadas', n: c.solicitadas, que: 'En proceso ante el SAT' },
      { nombre: 'Canceladas', n: c.canceladas, que: 'El SAT las confirmó' },
      { nombre: 'Rechazadas', n: c.rechazadas, que: 'El comprobante sigue vigente' },
      { nombre: 'Sin confirmar', n: c.pendientes, que: 'Se reintentan solas' },
    ];
  });

  private query: EventosQuery = {};
  protected readonly pager = new Pager<Evento>(
    (cursor) => this.api.listEventos({ ...this.query, cursor }),
    this.errors,
  );

  private readonly filtrosModel = signal({
    operacion: '' as TipoOperacion | '',
    tenant: '',
    emisor: '',
    responsable: '' as Responsable | '',
    codigo: '',
    uuid: '',
    correlation_id: '',
    llave: '',
    referencia: '',
    from: '',
    to: '',
  });
  protected readonly filtros = form(this.filtrosModel, {
    submission: {
      action: async () => {
        await this.buscar();
        return undefined;
      },
    },
  });

  constructor() {
    void this.pager.reload();
  }

  protected elegir(v: Ventana): void {
    this.ventana.set(v);
  }

  protected actualizar(): void {
    this.refresco.update((n) => n + 1);
    void this.pager.reload();
  }

  /** Desde el tablero, que solo cuenta timbrado: filtra por responsable, código de error o cliente. */
  protected filtrar(cambio: { responsable?: Responsable; codigo?: string; tenant?: string }): void {
    this.filtrosModel.update((m) => ({
      ...m,
      operacion: 'timbrado',
      responsable: cambio.responsable ?? m.responsable,
      codigo: cambio.codigo ?? m.codigo,
      tenant: cambio.tenant ?? m.tenant,
    }));
    this.irABitacora();
  }

  protected verCancelaciones(): void {
    this.filtrosModel.update((m) => ({
      ...m,
      operacion: 'cancelacion',
      responsable: '',
      codigo: '',
    }));
    this.irABitacora();
  }

  private irABitacora(): void {
    void this.buscar();
    document.getElementById('bitacora')?.scrollIntoView?.({ behavior: 'smooth' });
  }

  protected limpiar(): void {
    this.filtrosModel.set({
      operacion: '',
      tenant: '',
      emisor: '',
      responsable: '',
      codigo: '',
      uuid: '',
      correlation_id: '',
      llave: '',
      referencia: '',
      from: '',
      to: '',
    });
    void this.buscar();
  }

  private buscar(): Promise<void> {
    const v = this.filtrosModel();
    this.query = {
      operacion: v.operacion || undefined,
      tenant: v.tenant.trim() || undefined,
      emisor: v.emisor.trim().toUpperCase() || undefined,
      responsable: v.responsable || undefined,
      codigo: v.codigo.trim() || undefined,
      uuid: v.uuid.trim() || undefined,
      correlation_id: v.correlation_id.trim() || undefined,
      llave: v.llave.trim() || undefined,
      referencia: v.referencia.trim() || undefined,
      from: toIso(v.from),
      to: toIso(v.to),
    };
    return this.pager.reload();
  }
}
