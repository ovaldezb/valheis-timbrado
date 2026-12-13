import { Component, inject, signal } from '@angular/core';
import { FormField, FormRoot, form } from '@angular/forms/signals';
import { Router, RouterLink } from '@angular/router';

import { AdminApi } from '../../core/api/admin-api';
import { TIPOS, type Emisor } from '../../core/api/models';
import { SesionStore } from '../../core/auth/sesion-store';
import { ErrorReporter, type Problem } from '../../shared/error-reporter';
import { Pager } from '../../shared/pager';
import { ProblemBox } from '../../shared/problem-box';
import { orNull } from '../../shared/text';
import { emisorSchema, emptyEmisor, toSeries } from './emisor-form';

@Component({
  selector: 'app-emisores-list',
  imports: [RouterLink, FormField, FormRoot, ProblemBox],
  templateUrl: './emisores-list.html',
})
export class EmisoresList {
  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);
  private readonly router = inject(Router);
  protected readonly sesion = inject(SesionStore);
  protected readonly tipos = TIPOS;
  protected readonly pager = new Pager<Emisor>(
    (cursor) => this.api.listEmisores({ cursor }),
    this.errors,
  );
  protected readonly createProblem = signal<Problem | null>(null);

  protected readonly nuevo = form(signal(emptyEmisor()), (p) => emisorSchema(p, true), {
    submission: {
      action: async (f) => {
        const v = f().value();
        this.createProblem.set(null);
        try {
          const e = await this.api.createEmisor({
            rfc: v.rfc.trim().toUpperCase(),
            nombre: v.nombre.trim(),
            regimen_fiscal: orNull(v.regimen_fiscal),
            codigo_postal: v.codigo_postal,
            registro_patronal: orNull(v.registro_patronal),
            series: toSeries(v.series),
          });
          await this.router.navigate(['/emisores', e.rfc]);
        } catch (e) {
          this.createProblem.set(this.errors.report(e));
        }
        return undefined;
      },
    },
  });

  constructor() {
    void this.pager.reload();
  }

  /** Tipos de documento que el emisor ya puede timbrar. */
  protected listos(e: Emisor): string {
    const ok = TIPOS.filter((t) => e.completitud[t.clave]?.completo).map((t) => t.nombre);
    return ok.length ? ok.join(', ') : 'Ninguno';
  }
}
