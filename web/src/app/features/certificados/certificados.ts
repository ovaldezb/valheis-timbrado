import { DatePipe } from '@angular/common';
import { Component, computed, inject, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { AdminApi } from '../../core/api/admin-api';
import type { Certificado } from '../../core/api/models';
import { conservar } from '../../shared/conservar';
import { CsdCarga } from '../../shared/csd-carga';
import { ErrorReporter } from '../../shared/error-reporter';
import { todas } from '../../shared/pager';
import { ProblemBox } from '../../shared/problem-box';
import { Sello, type TonoSello } from '../../shared/sello';
import { plazo, porUrgencia, type EstadoCsd } from '../../shared/vigencia';

const ESTADOS: Record<
  EstadoCsd,
  { badge: string; icono: string; nombre: string; tono: TonoSello }
> = {
  vencido: {
    badge: 'badge-error',
    icono: 'ri-close-circle-fill',
    nombre: 'Vencido',
    tono: 'error',
  },
  por_vencer: {
    badge: 'badge-warning',
    icono: 'ri-alarm-warning-fill',
    nombre: 'Por vencer',
    tono: 'warning',
  },
  sin: { badge: 'badge-neutral', icono: 'ri-subtract-line', nombre: 'Falta', tono: 'neutral' },
  vigente: {
    badge: 'badge-success',
    icono: 'ri-checkbox-circle-fill',
    nombre: 'Vigente',
    tono: 'primary',
  },
};

/** Los CSD de todos los RFC que la persona alcanza, del que urge al que no (spec 013). */
@Component({
  selector: 'app-certificados',
  imports: [CsdCarga, DatePipe, ProblemBox, RouterLink, Sello],
  templateUrl: './certificados.html',
})
export class Certificados {
  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);

  private readonly emisores = resource({ loader: () => todas((q) => this.api.listEmisores(q)) });
  private readonly cargados = conservar(this.emisores);
  protected readonly problem = this.errors.watch(this.emisores.error);
  protected readonly plazo = plazo;
  protected readonly estados = ESTADOS;

  protected readonly lista = computed(() => {
    const es = this.cargados();
    return es && porUrgencia(es, Date.now());
  });
  /** Lo que hay que saber al entrar, en una frase. */
  protected readonly resumen = computed(() => {
    const l = this.lista() ?? [];
    const n = (e: EstadoCsd) => l.filter((x) => x.estado === e).length;
    const partes = [
      [n('vencido'), 'vencido', 'vencidos'],
      [n('por_vencer'), 'por vencer', 'por vencer'],
      [n('sin'), 'sin certificado', 'sin certificado'],
    ] as const;
    const pendientes = partes
      .filter(([c]) => c > 0)
      .map(([c, uno, mas]) => `${c} ${c === 1 ? uno : mas}`);
    return pendientes.length ? pendientes.join(', ') : 'Todos vigentes';
  });
  protected readonly alDia = computed(() => this.lista()?.every((x) => x.estado === 'vigente'));

  /** RFC con el formulario abierto: uno a la vez. */
  protected readonly abierto = signal<string | null>(null);
  protected readonly hecho = signal<{ rfc: string; cert: Certificado; renovado: boolean } | null>(
    null,
  );

  protected alternar(rfc: string): void {
    this.hecho.set(null);
    this.abierto.update((a) => (a === rfc ? null : rfc));
  }

  protected cargado(rfc: string, cert: Certificado, renovado: boolean): void {
    this.abierto.set(null);
    this.hecho.set({ rfc, cert, renovado });
    this.emisores.reload();
  }
}
