import { DatePipe, DecimalPipe } from '@angular/common';
import { Component, computed, effect, inject, input, resource, signal } from '@angular/core';
import {
  FormField,
  FormRoot,
  form,
  min,
  readonly as soloLectura,
  required,
} from '@angular/forms/signals';
import { RouterLink } from '@angular/router';

import { AdminApi } from '../../core/api/admin-api';
import { TIPOS, type Emisor, type Plantilla } from '../../core/api/models';
import { ErrorReporter, type Problem } from '../../shared/error-reporter';
import { readAsBase64 } from '../../shared/files';
import { Pager } from '../../shared/pager';
import { ProblemBox } from '../../shared/problem-box';
import { orNull } from '../../shared/text';
import { emisorSchema, emptyEmisor, fromEmisor, toSeries } from './emisor-form';
import { emptyPlantilla, iva16, plantillaSchema, toPlantilla } from './plantilla-form';

/** Motivos de completitud del contrato, en palabras. */
// internal/emisor/emisor.go (Motivo*, Advertencia*)
const MOTIVOS: Record<string, string> = {
  inactivo: 'Emisor inactivo',
  sin_regimen_fiscal: 'Sin régimen fiscal',
  sin_serie: 'Sin serie asignada',
  sin_registro_patronal: 'Sin registro patronal',
  sin_csd: 'Sin CSD',
  csd_vencido: 'CSD vencido',
  csd_por_vencer: 'El CSD vence pronto',
};

@Component({
  selector: 'app-emisor-detail',
  imports: [DatePipe, DecimalPipe, RouterLink, FormField, FormRoot, ProblemBox],
  templateUrl: './emisor-detail.html',
})
export class EmisorDetail {
  /** De la ruta /emisores/:rfc */
  readonly rfc = input.required<string>();

  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);
  protected readonly tipos = TIPOS;

  protected readonly emisor = resource({
    params: () => this.rfc(),
    loader: ({ params }) => this.api.getEmisor(params),
  });
  protected readonly csd = resource({
    params: () => this.rfc(),
    loader: ({ params }) => this.api.listCsd(params),
  });
  protected readonly series = resource({
    params: () => this.rfc(),
    loader: ({ params }) => this.api.listSeries(params),
  });
  protected readonly plantillas = new Pager<Plantilla>(
    (cursor) => this.api.listPlantillas(this.rfc(), { cursor }),
    this.errors,
  );
  protected readonly loadProblem = this.errors.watch(this.emisor.error);
  protected readonly csdProblem = this.errors.watch(this.csd.error);
  protected readonly seriesProblem = this.errors.watch(this.series.error);

  protected readonly problem = signal<Problem | null>(null);
  protected readonly notice = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly confirmDisable = signal<string | null>(null);
  protected readonly editing = signal<string | null>(null);

  protected readonly value = computed<Emisor | undefined>(() =>
    this.emisor.hasValue() ? this.emisor.value() : undefined,
  );

  // --- Datos ---
  private readonly datosModel = signal(emptyEmisor());
  protected readonly datos = form(this.datosModel, (p) => emisorSchema(p, false), {
    submission: {
      action: async (f) => {
        const e = this.value();
        if (!e) return undefined;
        const v = f().value();
        await this.mutate('Datos guardados.', async () => {
          this.emisor.set(
            await this.api.updateEmisor(e.rfc, {
              version: e.version,
              nombre: v.nombre.trim(),
              regimen_fiscal: orNull(v.regimen_fiscal),
              codigo_postal: v.codigo_postal,
              registro_patronal: orNull(v.registro_patronal),
              series: toSeries(v.series),
              active: v.active,
            }),
          );
          this.series.reload();
        });
        return undefined;
      },
    },
  });

  // --- CSD: los archivos se leen en el navegador; la contraseña no se guarda en ningún lado ---
  protected readonly cer = signal<File | null>(null);
  protected readonly key = signal<File | null>(null);
  private readonly csdModel = signal({ password: '' });
  protected readonly csdForm = form(
    this.csdModel,
    (p) => required(p.password, { message: 'Escribe la contraseña de la llave' }),
    {
      submission: {
        action: async (f) => {
          const cer = this.cer();
          const key = this.key();
          if (!cer || !key) {
            this.problem.set({
              message: 'Elige el archivo .cer y el archivo .key.',
              fields: [],
              correlationId: null,
            });
            return undefined;
          }
          const password = f().value().password;
          await this.mutate('CSD cargado y validado por SW.', async () => {
            try {
              await this.api.uploadCsd(this.rfc(), {
                cer_base64: await readAsBase64(cer),
                key_base64: await readAsBase64(key),
                password,
              });
            } finally {
              this.csdModel.set({ password: '' });
            }
            this.cer.set(null);
            this.key.set(null);
            this.csd.reload();
            this.emisor.reload();
          });
          return undefined;
        },
      },
    },
  );

  // --- Folio inicial ---
  private readonly folioModel = signal({ serie: '', folio: 1 });
  protected readonly folio = form(
    this.folioModel,
    (p) => {
      required(p.serie, { message: 'Elige la serie' });
      min(p.folio, 1, { message: 'Desde 1' });
    },
    {
      submission: {
        action: async (f) => {
          const v = f().value();
          await this.mutate(`La serie ${v.serie} sigue en el folio ${v.folio}.`, async () => {
            await this.api.setFolioInicial(this.rfc(), v.serie, v.folio);
            this.series.reload();
          });
          return undefined;
        },
      },
    },
  );

  // --- Plantillas ---
  protected readonly plantillaModel = signal(emptyPlantilla());
  protected readonly plantilla = form(
    this.plantillaModel,
    (p) => {
      plantillaSchema(p);
      // La clave identifica la plantilla: no se cambia al editar
      soloLectura(p.clave, () => this.editing() !== null);
    },
    {
      submission: {
        action: async (f) => {
          const body = toPlantilla(f().value());
          const editing = this.editing();
          const actual = this.plantillas.items().find((p) => p.clave === editing);
          await this.mutate(editing ? 'Plantilla actualizada.' : 'Plantilla creada.', async () => {
            if (editing && actual) {
              const { clave: _clave, ...cambios } = body;
              await this.api.updatePlantilla(this.rfc(), editing, {
                version: actual.version,
                ...cambios,
              });
            } else {
              await this.api.createPlantilla(this.rfc(), body);
            }
            this.cancelPlantilla();
            await this.plantillas.reload();
            this.emisor.reload();
          });
          return undefined;
        },
      },
    },
  );

  constructor() {
    effect(() => {
      const e = this.value();
      if (e) {
        this.datosModel.set(fromEmisor(e));
      }
    });
    effect(() => {
      this.rfc();
      void this.plantillas.reload();
    });
  }

  protected motivo(m: string): string {
    return MOTIVOS[m] ?? m;
  }

  protected pick(which: 'cer' | 'key', ev: Event): void {
    const file = (ev.target as HTMLInputElement).files?.item(0) ?? null;
    (which === 'cer' ? this.cer : this.key).set(file);
  }

  protected async disableCsd(numero: string): Promise<void> {
    this.confirmDisable.set(null);
    await this.mutate(`Certificado ${numero} desactivado.`, async () => {
      await this.api.disableCsd(this.rfc(), numero);
      this.csd.reload();
      this.emisor.reload();
    });
  }

  protected addImpuesto(): void {
    this.plantillaModel.update((m) => ({ ...m, impuestos: [...m.impuestos, iva16()] }));
  }

  protected removeImpuesto(i: number): void {
    this.plantillaModel.update((m) => ({ ...m, impuestos: m.impuestos.filter((_, j) => j !== i) }));
  }

  protected editPlantilla(p: Plantilla): void {
    this.editing.set(p.clave);
    this.plantillaModel.set({
      clave: p.clave,
      clave_prod_serv: p.clave_prod_serv,
      clave_unidad: p.clave_unidad,
      unidad: p.unidad ?? '',
      descripcion: p.descripcion,
      objeto_imp: p.objeto_imp,
      impuestos: p.impuestos.map((i) => ({ ...i, tasa_o_cuota: i.tasa_o_cuota ?? '' })),
    });
  }

  protected cancelPlantilla(): void {
    this.editing.set(null);
    this.plantillaModel.set(emptyPlantilla());
  }

  protected async togglePlantilla(p: Plantilla): Promise<void> {
    await this.mutate(p.active ? 'Plantilla desactivada.' : 'Plantilla activada.', async () => {
      await this.api.updatePlantilla(this.rfc(), p.clave, {
        version: p.version,
        active: !p.active,
      });
      await this.plantillas.reload();
    });
  }

  private async mutate(ok: string, action: () => Promise<void>): Promise<void> {
    this.busy.set(true);
    this.problem.set(null);
    this.notice.set(null);
    try {
      await action();
      this.notice.set(ok);
    } catch (e) {
      this.problem.set(this.errors.report(e));
      this.emisor.reload();
    } finally {
      this.busy.set(false);
    }
  }
}
