import { DatePipe, DecimalPipe } from '@angular/common';
import { Component, computed, inject, resource, signal } from '@angular/core';

import { AdminApi } from '../../core/api/admin-api';
import { TIPOS, type Reporte, type Tendencia } from '../../core/api/models';
import { SesionStore } from '../../core/auth/sesion-store';
import {
  cambio,
  cambioDeExito,
  enPalabras,
  exito,
  reporteCsv,
  ultimosDias,
} from '../../shared/comparar';
import { Ayuda } from '../../shared/ayuda';
import { Comparativo } from '../../shared/comparativo';
import { conservar } from '../../shared/conservar';
import { descargar, responsable } from '../../shared/control';
import { ErrorReporter } from '../../shared/error-reporter';
import { GraficaLinea, type PuntoLinea } from '../../shared/graficas/grafica-linea';
import { modelo, rumbo } from '../../shared/graficas/pronostico';
import { todas } from '../../shared/pager';
import { ProblemBox } from '../../shared/problem-box';

const PERIODOS = [
  { dias: 7, nombre: '7 días' },
  { dias: 28, nombre: '4 semanas' },
  { dias: 84, nombre: '12 semanas' },
] as const;

/** Un periodo contra el anterior, con su tendencia (spec 013). Igual para los dos roles. */
@Component({
  selector: 'app-reportes',
  imports: [Ayuda, Comparativo, DatePipe, DecimalPipe, GraficaLinea, ProblemBox],
  templateUrl: './reportes.html',
})
export class Reportes {
  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);
  protected readonly sesion = inject(SesionStore);

  protected readonly periodos = PERIODOS;
  protected readonly dias = signal<number>(28);
  protected readonly tenant = signal('');
  protected readonly emisor = signal('');
  protected readonly responsable = responsable;

  private readonly emisoresR = resource({ loader: () => todas((q) => this.api.listEmisores(q)) });
  protected readonly tenants = resource({
    params: () => (this.sesion.puede('tenant.listar') ? true : undefined),
    loader: () => todas((q) => this.api.listTenants(q)),
  });
  /** Los RFC que se pueden elegir: los del cliente elegido, o todos. */
  protected readonly emisores = computed(() => {
    const es = this.emisoresR.hasValue() ? this.emisoresR.value() : [];
    const ts = this.tenants.hasValue() ? this.tenants.value() : [];
    const t = ts.find((x) => x.id === this.tenant());
    return t ? es.filter((e) => t.emisores.includes(e.rfc)) : es;
  });
  protected readonly tipos: ReadonlyMap<string, string> = new Map(
    TIPOS.map((t) => [t.clave, t.nombre]),
  );
  protected readonly clientes = computed(
    () => new Map((this.tenants.hasValue() ? this.tenants.value() : []).map((t) => [t.id, t.name])),
  );

  protected readonly datos = resource({
    params: () => ({ dias: this.dias(), tenant: this.tenant(), emisor: this.emisor() }),
    loader: async ({ params }): Promise<{ reporte: Reporte; serie: Tendencia }> => {
      const { from, to } = ultimosDias(params.dias, Date.now());
      const alcance = { tenant: params.tenant, emisor: params.emisor };
      const [reporte, serie] = await Promise.all([
        this.api.getReporte(from, to, alcance),
        this.api.getTendencia(from, to, 'dia', alcance),
      ]);
      return { reporte, serie };
    },
  });
  private readonly vistos = conservar(this.datos);
  protected readonly problem = this.errors.watch(this.datos.error);

  protected readonly vista = computed(() => {
    const d = this.vistos();
    if (!d) return null;
    const r = d.reporte;
    const ps = d.serie.puntos;
    const m = modelo(ps, (p) => p.timbrados);
    const ex = exito(r.actual);
    const ce = cambioDeExito(r.actual, r.anterior);
    const fallos = r.actual.fallos;
    return {
      r,
      dias: ps.length,
      puntos: ps.map((p): PuntoLinea => ({ ...p, valor: p.timbrados })),
      modelo: m,
      tendencia: !m
        ? 'Hacen falta más días para ver una tendencia.'
        : rumbo(m) === 'estable'
          ? 'Dentro del periodo no hay una tendencia clara.'
          : `Dentro del periodo ${rumbo(m) === 'alza' ? 'sube' : 'baja'} ${num(Math.abs(m.pendiente) * 7)} timbres diarios cada semana.`,
      contra: contra(enPalabras(cambio(r.actual.timbrados, r.anterior.timbrados))),
      porDia: ps.length ? r.actual.timbrados / ps.length : 0,
      exito: ex === null ? null : ex * 100,
      calidad: !ce
        ? ''
        : !ce.significativo
          ? 'Sin cambio claro contra el periodo anterior.'
          : `${ce.puntos > 0 ? 'Mejoró' : 'Empeoró'} ${num(Math.abs(ce.puntos))} puntos.`,
      empeoro: !!ce?.significativo && ce.puntos < 0,
      errores: r.errores.map((e) => ({
        ...e,
        parte: fallos ? Math.min(100, (e.cantidad / fallos) * 100) : 0,
      })),
    };
  });

  protected elegirTenant(id: string): void {
    this.tenant.set(id);
    this.emisor.set('');
  }

  protected csv(r: Reporte): void {
    const dia = (iso: string) => iso.slice(0, 10);
    const quien = this.emisor() || this.tenant() || this.sesion.tenant()?.id || 'todos';
    descargar(
      new Blob([reporteCsv(r)], { type: 'text/csv;charset=utf-8' }),
      `reporte-${quien}-${dia(r.desde)}-${dia(r.hasta)}.csv`,
    );
  }
}

function contra(c: string | null): string {
  if (!c) return '';
  return c === 'igual' ? ', igual que el periodo anterior' : `, ${c} que el periodo anterior`;
}

function num(n: number): string {
  return n.toLocaleString('es-MX', { maximumFractionDigits: n < 10 ? 1 : 0 });
}
