import { DatePipe } from '@angular/common';
import { Component, computed, inject, input, output, signal } from '@angular/core';
import { FormField, FormRoot, form, required } from '@angular/forms/signals';

import { AdminApi } from '../core/api/admin-api';
import type { Certificado } from '../core/api/models';
import { ErrorReporter, type Problem } from './error-reporter';
import { leerCer, type DatosCer } from './certificado';
import { readAsBase64 } from './files';
import { ProblemBox } from './problem-box';
import { Sello } from './sello';

type Cual = 'cer' | 'key';
/** Un .cer o .key del SAT pesa un par de KB; algo mayor es otro archivo. */
const MAX_BYTES = 50_000;

/**
 * Carga o renueva el CSD de un RFC (spec 013). Los archivos se leen en el navegador y van directo a la
 * API; la contraseña se borra al terminar. El certificado anterior no se toca: sigue sirviendo hasta
 * que el PAC acepta el nuevo.
 */
@Component({
  selector: 'app-csd-carga',
  imports: [DatePipe, FormField, FormRoot, ProblemBox, Sello],
  template: `
    <form [formRoot]="csd" novalidate class="space-y-4">
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        @for (z of zonas; track z.cual) {
          @let f = archivo(z.cual)();
          @let mal = z.cual === 'cer' && !!objecion();
          <label
            class="flex min-h-28 cursor-pointer items-center gap-4 rounded-box border-2 p-4 transition-colors focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-accent hover:border-primary"
            [class.border-dashed]="!f"
            [class.border-base-300]="!f && sobre() !== z.cual"
            [class.border-primary]="sobre() === z.cual"
            [class.bg-base-200]="sobre() === z.cual"
            [class.border-success]="f && !mal && sobre() !== z.cual"
            [class.border-error]="mal && sobre() !== z.cual"
            (dragover)="encima($event, z.cual)"
            (dragleave)="sobre.set(null)"
            (drop)="soltar($event)"
          >
            <i
              class="text-3xl"
              [class]="
                mal
                  ? 'ri-close-circle-fill text-error'
                  : f
                    ? 'ri-checkbox-circle-fill text-success'
                    : z.icono + ' text-primary'
              "
              aria-hidden="true"
            ></i>
            <span class="min-w-0">
              <span class="block font-medium">{{ z.nombre }}</span>
              <span class="block truncate text-sm text-base-content/75">{{
                f ? f.name : 'Elige el archivo o arrástralo aquí'
              }}</span>
            </span>
            <input
              class="sr-only"
              type="file"
              [id]="z.cual"
              [accept]="'.' + z.cual"
              (change)="elegir($event)"
            />
          </label>
        }
      </div>
      @if (leido(); as c) {
        <div
          class="flex items-start gap-4 rounded-box border p-4 motion-safe:animate-aparece"
          [class.border-success]="!objecion()"
          [class.border-error]="objecion()"
          role="status"
        >
          <app-sello
            class="size-14 text-lg"
            [tono]="objecion() ? 'error' : 'success'"
            [icono]="objecion() ? 'ri-close-line' : 'ri-check-line'"
            [estampar]="true"
          />
          <div class="min-w-0">
            <p class="font-medium">{{ objecion() ?? 'Es el certificado correcto' }}</p>
            <p class="text-sm text-base-content/75">
              <code>{{ c.rfc }}</code> {{ c.nombre }}. Vigente hasta el
              {{ c.hasta | date: 'longDate' }}.
            </p>
            <p class="text-xs text-base-content/75">
              Lo leímos en tu equipo; todavía no se ha enviado nada.
            </p>
          </div>
        </div>
      }
      <div class="max-w-sm">
        <label class="field-label" for="pass">Contraseña de la llave</label>
        <input
          class="input w-full"
          id="pass"
          type="password"
          autocomplete="off"
          [formField]="csd.password"
        />
        @if (csd.password().touched() && csd.password().invalid()) {
          <p class="field-error">{{ csd.password().errors()[0]?.message }}</p>
        }
      </div>
      <app-problem [problem]="problem()" />
      <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
        <button
          type="submit"
          class="btn btn-primary"
          [disabled]="csd().submitting() || !!objecion()"
        >
          @if (csd().submitting()) {
            <span class="loading loading-sm loading-spinner" aria-hidden="true"></span>
            Validando con el PAC…
          } @else {
            {{ renovar() ? 'Renovar CSD' : 'Cargar CSD' }}
          }
        </button>
        <p class="flex flex-1 basis-64 items-start gap-2 text-sm text-base-content/75">
          <i class="ri-lock-2-line text-lg leading-5 text-success" aria-hidden="true"></i>
          <span>
            La llave y su contraseña van directo al PAC. No se guardan aquí.
            @if (renovar()) {
              El certificado anterior sigue activo hasta que el nuevo quede aceptado.
            }
          </span>
        </p>
      </div>
    </form>
  `,
})
export class CsdCarga {
  readonly rfc = input.required<string>();
  readonly renovar = input(false);
  readonly cargado = output<Certificado>();

  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);

  protected readonly zonas = [
    { cual: 'cer', nombre: 'Certificado (.cer)', icono: 'ri-award-line' },
    { cual: 'key', nombre: 'Llave privada (.key)', icono: 'ri-key-2-line' },
  ] as const;
  private readonly cer = signal<File | null>(null);
  private readonly key = signal<File | null>(null);
  /** Lo que dice el .cer elegido; null si no se pudo leer (entonces decide la API). */
  protected readonly leido = signal<DatosCer | null>(null);
  /** Por qué ese certificado no sirve para este RFC. */
  protected readonly objecion = computed(() => {
    const c = this.leido();
    if (!c) return null;
    if (c.rfc !== this.rfc()) return `Es de otro RFC: aquí va el de ${this.rfc()}`;
    if (c.esFiel) return 'Es una e.firma, no un certificado de sello digital';
    return +c.hasta <= Date.now() ? 'Este certificado ya venció' : null;
  });
  protected readonly sobre = signal<Cual | null>(null);
  protected readonly problem = signal<Problem | null>(null);

  private readonly model = signal({ password: '' });
  protected readonly csd = form(
    this.model,
    (p) => required(p.password, { message: 'Escribe la contraseña de la llave' }),
    {
      submission: {
        action: async (f) => {
          await this.enviar(f().value().password);
          return undefined;
        },
      },
    },
  );

  protected archivo(c: Cual) {
    return c === 'cer' ? this.cer : this.key;
  }

  protected elegir(ev: Event): void {
    const f = (ev.target as HTMLInputElement).files?.item(0);
    if (f) this.recibir([f]);
  }

  protected encima(ev: DragEvent, c: Cual): void {
    ev.preventDefault();
    this.sobre.set(c);
  }

  protected soltar(ev: DragEvent): void {
    ev.preventDefault();
    this.sobre.set(null);
    this.recibir([...(ev.dataTransfer?.files ?? [])]);
  }

  /** Cada archivo va a su lugar por su extensión: se pueden soltar los dos juntos en cualquiera. */
  private recibir(files: readonly File[]): void {
    this.problem.set(null);
    for (const f of files) {
      const c = /\.(cer|key)$/i.exec(f.name)?.[1].toLowerCase() as Cual | undefined;
      if (!c) {
        this.avisar(`${f.name} no es un archivo .cer ni .key.`);
      } else if (f.size > MAX_BYTES) {
        this.avisar(`${f.name} es demasiado grande para ser un CSD del SAT.`);
      } else {
        this.archivo(c).set(f);
        if (c === 'cer') void this.leer(f);
      }
    }
  }

  private async leer(f: File): Promise<void> {
    this.leido.set(null);
    const datos = leerCer(new Uint8Array(await f.arrayBuffer()));
    if (this.cer() === f) this.leido.set(datos); // no, si ya se eligió otro
  }

  private async enviar(password: string): Promise<void> {
    const cer = this.cer();
    const key = this.key();
    if (!cer || !key) {
      this.avisar('Elige el archivo .cer y el archivo .key.');
      return;
    }
    this.problem.set(null);
    try {
      const c = await this.api.uploadCsd(this.rfc(), {
        cer_base64: await readAsBase64(cer),
        key_base64: await readAsBase64(key),
        password,
      });
      this.cer.set(null);
      this.key.set(null);
      this.leido.set(null);
      this.cargado.emit(c);
    } catch (e) {
      this.problem.set(this.errors.report(e));
    } finally {
      this.model.set({ password: '' });
    }
  }

  private avisar(message: string): void {
    this.problem.set({ message, fields: [], correlationId: null });
  }
}
