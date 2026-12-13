import { DatePipe, DecimalPipe } from '@angular/common';
import { Component, computed, inject, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { AdminApi } from '../../core/api/admin-api';
import type { Corte, CuentaTenant } from '../../core/api/models';
import { SesionStore } from '../../core/auth/sesion-store';
import { descargar, mesActual, mesAnterior, pesos, porcentaje, precio } from '../../shared/control';
import { ErrorReporter, type Problem } from '../../shared/error-reporter';
import { ProblemBox } from '../../shared/problem-box';

const PERIODO = /^\d{4}-(0[1-9]|1[0-2])$/;

@Component({
  selector: 'app-facturacion',
  imports: [DatePipe, DecimalPipe, RouterLink, ProblemBox],
  templateUrl: './facturacion.html',
})
export class Facturacion {
  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);

  protected readonly sesion = inject(SesionStore);
  protected readonly pesos = pesos;
  protected readonly precio = precio;
  protected readonly porcentaje = porcentaje;
  protected readonly maximo = mesActual(new Date());

  protected readonly periodo = signal(mesAnterior(new Date()));
  protected readonly estado = resource({
    params: () => (PERIODO.test(this.periodo()) ? this.periodo() : undefined),
    loader: ({ params }) => this.api.getFacturacion(params),
  });
  protected readonly loadProblem = this.errors.watch(this.estado.error);

  /** Solo meses vencidos y sin cierre. */
  protected readonly cerrable = computed(
    () =>
      this.sesion.puede('facturacion.cerrar') &&
      this.estado.hasValue() &&
      this.estado.value().cierre === null &&
      this.periodo() < this.maximo,
  );
  protected readonly confirmar = signal(false);
  protected readonly busy = signal(false);
  protected readonly problem = signal<Problem | null>(null);
  protected readonly corte = signal<Corte | null>(null);
  protected readonly descargando = signal<string | null>(null);

  protected elegir(v: string): void {
    if (PERIODO.test(v)) {
      this.periodo.set(v);
      this.confirmar.set(false);
      this.corte.set(null);
      this.problem.set(null);
    }
  }

  protected async cerrar(): Promise<void> {
    this.confirmar.set(false);
    this.busy.set(true);
    this.problem.set(null);
    try {
      this.corte.set(await this.api.cerrarPeriodo(this.periodo()));
      this.estado.reload();
    } catch (e) {
      this.problem.set(this.errors.report(e));
    } finally {
      this.busy.set(false);
    }
  }

  protected async detalle(t: CuentaTenant): Promise<void> {
    this.descargando.set(t.tenant_id);
    this.problem.set(null);
    try {
      const blob = await this.api.detalleFacturable(this.periodo(), t.tenant_id);
      descargar(blob, `timbres-${t.tenant_id}-${this.periodo()}.csv`);
    } catch (e) {
      this.problem.set(this.errors.report(e));
    } finally {
      this.descargando.set(null);
    }
  }
}
