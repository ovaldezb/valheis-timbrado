import { Component, computed, inject, input, resource, signal, type OnInit } from '@angular/core';
import {
  FormField,
  FormRoot,
  email,
  form,
  maxLength,
  pattern,
  required,
} from '@angular/forms/signals';
import { Router, RouterLink } from '@angular/router';

import { AdminApi } from '../../core/api/admin-api';
import { ApiError } from '../../core/api/api-error';
import { TIPOS, type Emisor, type Tenant, type Token } from '../../core/api/models';
import { Ayuda } from '../../shared/ayuda';
import { CsdCarga } from '../../shared/csd-carga';
import { ErrorReporter, type Problem } from '../../shared/error-reporter';
import { todas } from '../../shared/pager';
import { ProblemBox } from '../../shared/problem-box';
import { Sello } from '../../shared/sello';
import { orNull } from '../../shared/text';
import { emisorSchema, emptyEmisor, toSeries } from '../emisores/emisor-form';
import { TenantTokens } from '../tenants/tenant-tokens';
import {
  PASOS,
  SERIES_SUGERIDAS,
  foliosPorSerie,
  hechos,
  idSugerido,
  type ClavePaso,
} from './alta-pasos';

const SIN_FOLIOS = {
  ingreso_carta_porte: '',
  traslado_carta_porte: '',
  ingreso: '',
  pago: '',
  egreso: '',
  nomina: '',
};

/**
 * Alta guiada: cliente, RFC, series, certificado, token y acceso (spec 013). Cada paso se guarda en la
 * API al terminarlo y la dirección lleva el cliente y el RFC: al recargar se retoma donde iba.
 */
@Component({
  selector: 'app-alta',
  imports: [Ayuda, CsdCarga, FormField, FormRoot, ProblemBox, RouterLink, Sello, TenantTokens],
  templateUrl: './alta.html',
})
export class Alta implements OnInit {
  /** De la dirección: /alta?cliente=…&rfc=… */
  readonly cliente = input<string>();
  readonly rfc = input<string>();

  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);
  private readonly router = inject(Router);

  protected readonly pasos = PASOS;
  protected readonly tipos = TIPOS;

  protected readonly tenant = signal<Tenant | null>(null);
  protected readonly emisor = signal<Emisor | null>(null);
  private readonly tokens = signal<readonly Token[]>([]);
  protected readonly invitado = signal<string | null>(null);

  protected readonly paso = signal<ClavePaso | 'fin'>('cliente');
  protected readonly cargando = signal(false);
  protected readonly busy = signal(false);
  protected readonly problem = signal<Problem | null>(null);

  protected readonly listos = computed(() =>
    hechos(
      {
        tenant: this.tenant(),
        emisor: this.emisor(),
        tokens: this.tokens(),
        invitado: this.invitado() !== null,
      },
      Date.now(),
    ),
  );
  protected readonly numero = computed(() => PASOS.findIndex((p) => p.clave === this.paso()) + 1);
  /** Lo que el RFC ya puede timbrar y lo que no, para el cierre. */
  protected readonly puede = computed(() => {
    const c = this.emisor()?.completitud ?? {};
    return TIPOS.filter((t) => c[t.clave]?.completo).map((t) => t.nombre);
  });

  // --- 1. Cliente ---
  protected readonly nuevoCliente = signal(true);
  protected readonly tenants = resource({ loader: () => todas((q) => this.api.listTenants(q)) });
  protected readonly elegido = signal('');
  protected readonly clienteForm = form(
    signal({ name: '', id: '' }),
    (p) => {
      required(p.name, { message: 'Escribe el nombre' });
      maxLength(p.name, 100, { message: 'Máximo 100 caracteres' });
      required(p.id, { message: 'Escribe el identificador' });
      pattern(p.id, /^[a-z0-9-]{3,40}$/, { message: '3 a 40: minúsculas, números y guiones' });
    },
    {
      submission: {
        action: async (f) => {
          const v = f().value();
          await this.mutate(async () => {
            this.tenant.set(
              await this.api.createTenant({ id: v.id, name: v.name.trim(), emisores: [] }),
            );
            await this.avanzar('rfc');
          });
          return undefined;
        },
      },
    },
  );

  // --- 2. RFC ---
  /** RFC que ya estaba dado de alta: se puede usar sin volver a capturarlo. */
  protected readonly existente = signal<string | null>(null);
  /** Otros clientes que ya timbran con ese RFC: compartirlo es dejar que ambos lo administren. */
  protected readonly compartido = computed(() => {
    const rfc = this.existente();
    const ts = this.tenants.hasValue() ? this.tenants.value() : [];
    return ts
      .filter((t) => rfc && t.id !== this.tenant()?.id && t.emisores.includes(rfc))
      .map((t) => t.name)
      .join(', ');
  });
  protected readonly rfcForm = form(signal(emptyEmisor()), (p) => emisorSchema(p, true), {
    submission: {
      action: async (f) => {
        const v = f().value();
        const rfc = v.rfc.trim().toUpperCase();
        this.existente.set(null);
        await this.mutate(async () => {
          try {
            this.emisor.set(
              await this.api.createEmisor({
                rfc,
                nombre: v.nombre.trim(),
                regimen_fiscal: orNull(v.regimen_fiscal),
                codigo_postal: v.codigo_postal,
                registro_patronal: orNull(v.registro_patronal),
              }),
            );
          } catch (e) {
            if (e instanceof ApiError && e.code === 'already_exists') {
              this.existente.set(rfc);
              return;
            }
            throw e;
          }
          await this.vincular(rfc);
        });
        return undefined;
      },
    },
  });

  // --- 3. Series ---
  private readonly seriesModel = signal({
    series: emptyEmisor().series,
    folios: { ...SIN_FOLIOS },
  });
  protected readonly seriesForm = form(
    this.seriesModel,
    (p) => {
      for (const t of TIPOS) {
        pattern(p.series[t.clave], /^[A-Za-z0-9]{0,25}$/, {
          message: 'Letras y números, máximo 25',
        });
        pattern(p.folios[t.clave], /^([1-9]\d{0,9})?$/, { message: 'Un número desde 1' });
      }
    },
    {
      submission: {
        action: async (f) => {
          const v = f().value();
          const e = this.emisor();
          if (!e) return undefined;
          if (!Object.values(v.series).some((s) => s.trim())) {
            this.avisar('Escribe al menos una serie: sin serie no se puede timbrar.');
            return undefined;
          }
          const r = foliosPorSerie(v.series, v.folios);
          if ('conflicto' in r) {
            this.avisar(
              `La serie ${r.conflicto} tiene dos folios distintos. Una serie lleva una sola numeración.`,
            );
            return undefined;
          }
          await this.mutate(async () => {
            this.emisor.set(
              await this.api.updateEmisor(e.rfc, {
                version: e.version,
                series: toSeries(v.series),
              }),
            );
            for (const [serie, folio] of r.folios) {
              if (folio > 1) await this.api.setFolioInicial(e.rfc, serie, folio);
            }
            await this.avanzar('csd');
          });
          return undefined;
        },
      },
    },
  );

  // --- 6. Acceso ---
  protected readonly accesoForm = form(
    signal({ nombre: '', email: '' }),
    (p) => {
      required(p.nombre, { message: 'Escribe el nombre' });
      maxLength(p.nombre, 100, { message: 'Máximo 100 caracteres' });
      required(p.email, { message: 'Escribe el correo' });
      email(p.email, { message: 'Revisa el correo' });
    },
    {
      submission: {
        action: async (f) => {
          const v = f().value();
          const t = this.tenant();
          if (!t) return undefined;
          await this.mutate(async () => {
            const u = await this.api.createUsuario({
              nombre: v.nombre.trim(),
              email: v.email.trim(),
              rol: 'admin',
              tenant_id: t.id,
            });
            this.invitado.set(u.email);
            await this.avanzar('fin');
          });
          return undefined;
        },
      },
    },
  );

  ngOnInit(): void {
    void this.retomar();
  }

  /** Con un cliente en la dirección, carga lo que ya hay y va al primer paso pendiente. */
  private async retomar(): Promise<void> {
    const id = this.cliente();
    const rfc = this.rfc();
    if (!id) return;
    this.cargando.set(true);
    await this.mutate(async () => {
      await this.abrirTenant(id);
      if (rfc) this.abrirEmisor(await this.api.getEmisor(rfc));
      const listos = this.listos();
      this.paso.set(PASOS.find((p) => !listos.has(p.clave))?.clave ?? 'fin');
    });
    this.cargando.set(false);
  }

  private async abrirTenant(id: string): Promise<void> {
    const [t, tokens] = await Promise.all([this.api.getTenant(id), this.api.listTokens(id)]);
    this.tenant.set(t);
    this.tokens.set(tokens.items);
  }

  private abrirEmisor(e: Emisor): void {
    this.emisor.set(e);
    const series = emptyEmisor().series;
    for (const t of TIPOS) series[t.clave] = e.series[t.clave] ?? '';
    this.seriesModel.set({ series, folios: { ...SIN_FOLIOS } });
  }

  /** Mientras nadie edite el identificador, sigue al nombre. */
  protected sugerirId(): void {
    const { id, name } = this.clienteForm;
    if (!id().dirty()) id().value.set(idSugerido(name().value()));
  }

  protected usarCliente(): Promise<void> {
    const id = this.elegido();
    if (!id) {
      this.avisar('Elige un cliente.');
      return Promise.resolve();
    }
    return this.mutate(async () => {
      await this.abrirTenant(id);
      await this.avanzar('rfc');
    });
  }

  protected usarExistente(rfc: string): Promise<void> {
    return this.mutate(async () => {
      this.abrirEmisor(await this.api.getEmisor(rfc));
      this.existente.set(null);
      await this.vincular(rfc);
    });
  }

  /** Agrega el RFC a los que puede usar el cliente. */
  private async vincular(rfc: string): Promise<void> {
    const t = this.tenant();
    if (!t) return;
    if (!t.emisores.includes(rfc)) {
      this.tenant.set(
        await this.api.updateTenant(t.id, {
          version: t.version,
          emisores: [...t.emisores, rfc],
        }),
      );
    }
    await this.avanzar('series');
  }

  protected sugerirSeries(): void {
    this.seriesModel.update((m) => ({
      ...m,
      series: Object.fromEntries(
        TIPOS.map((t) => [t.clave, m.series[t.clave] || SERIES_SUGERIDAS[t.clave]]),
      ) as typeof m.series,
    }));
  }

  protected csdCargado(): Promise<void> {
    return this.mutate(() => this.releerEmisor());
  }

  private async releerEmisor(): Promise<void> {
    const e = this.emisor();
    if (e) this.emisor.set(await this.api.getEmisor(e.rfc));
  }

  protected async tokenEmitido(): Promise<void> {
    const t = this.tenant();
    if (t) await this.mutate(async () => this.tokens.set((await this.api.listTokens(t.id)).items));
  }

  /** Un paso se puede abrir si ya quedó o si es el que sigue. */
  protected disponible(c: ClavePaso): boolean {
    const i = PASOS.findIndex((p) => p.clave === c);
    const listos = this.listos();
    // Sin cliente y RFC no hay a qué ponerle lo demás; lo que sigue se puede dejar para después
    return (
      listos.has(c) || i === 0 || (i === 1 && listos.has('cliente')) || (i > 1 && listos.has('rfc'))
    );
  }

  protected abrir(c: ClavePaso): void {
    this.problem.set(null);
    this.paso.set(c);
  }

  protected async avanzar(c: ClavePaso | 'fin'): Promise<void> {
    this.paso.set(c);
    await this.router.navigate([], {
      queryParams: { cliente: this.tenant()?.id, rfc: this.emisor()?.rfc },
      replaceUrl: true,
    });
  }

  /** Otro RFC para el mismo cliente. */
  protected async otro(): Promise<void> {
    this.emisor.set(null);
    this.rfcForm().value.set(emptyEmisor());
    this.rfcForm().reset();
    this.seriesModel.set({ series: emptyEmisor().series, folios: { ...SIN_FOLIOS } });
    await this.avanzar('rfc');
  }

  private avisar(message: string): void {
    this.problem.set({ message, fields: [], correlationId: null });
  }

  private async mutate(action: () => Promise<unknown>): Promise<void> {
    this.busy.set(true);
    this.problem.set(null);
    try {
      await action();
    } catch (e) {
      this.problem.set(this.errors.report(e));
    } finally {
      this.busy.set(false);
    }
  }
}
