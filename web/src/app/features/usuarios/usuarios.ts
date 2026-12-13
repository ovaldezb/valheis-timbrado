import { Component, computed, inject, resource, signal } from '@angular/core';
import { FormField, FormRoot, email, form, maxLength, required } from '@angular/forms/signals';

import { AdminApi } from '../../core/api/admin-api';
import type { Rol, Usuario } from '../../core/api/models';
import { SesionStore } from '../../core/auth/sesion-store';
import { ErrorReporter, type Problem } from '../../shared/error-reporter';
import { Pager, todas } from '../../shared/pager';
import { ProblemBox } from '../../shared/problem-box';

/** Quién entra al portal, con qué rol y a qué cliente (spec 013). */
@Component({
  selector: 'app-usuarios',
  imports: [FormField, FormRoot, ProblemBox],
  templateUrl: './usuarios.html',
})
export class Usuarios {
  private readonly api = inject(AdminApi);
  private readonly errors = inject(ErrorReporter);
  protected readonly sesion = inject(SesionStore);

  protected readonly pager = new Pager<Usuario>(
    (cursor) => this.api.listUsuarios({ cursor }),
    this.errors,
  );
  protected readonly tenants = resource({ loader: () => todas((q) => this.api.listTenants(q)) });
  protected readonly tenantsProblem = this.errors.watch(this.tenants.error);
  private readonly nombres = computed(
    () => new Map((this.tenants.hasValue() ? this.tenants.value() : []).map((t) => [t.id, t.name])),
  );

  protected readonly problem = signal<Problem | null>(null);
  protected readonly notice = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly confirmar = signal<string | null>(null);

  private readonly model = signal(vacio());
  protected readonly nuevo = form(
    this.model,
    (p) => {
      required(p.nombre, { message: 'Escribe el nombre' });
      maxLength(p.nombre, 100, { message: 'Máximo 100 caracteres' });
      required(p.email, { message: 'Escribe el correo' });
      email(p.email, { message: 'Revisa el correo' });
      required(p.tenant_id, {
        message: 'Elige el cliente',
        when: ({ valueOf }) => valueOf(p.rol) === 'admin',
      });
    },
    {
      submission: {
        action: async (f) => {
          const v = f().value();
          await this.mutate(async () => {
            const u = await this.api.createUsuario({
              email: v.email.trim(),
              nombre: v.nombre.trim(),
              rol: v.rol,
              tenant_id: v.rol === 'admin' ? v.tenant_id : '',
            });
            this.model.set(vacio());
            this.nuevo().reset();
            return u.invitado
              ? `Invitación enviada a ${u.email}. La contraseña temporal vence en 3 días.`
              : `${u.email} ya tenía cuenta: entra con su contraseña de siempre.`;
          });
          return undefined;
        },
      },
    },
  );

  constructor() {
    void this.pager.reload();
  }

  protected acceso(u: Usuario): string {
    return u.rol === 'super_admin'
      ? 'Super administrador'
      : `Administrador de ${this.nombres().get(u.tenant_id ?? '') ?? u.tenant_id}`;
  }

  protected reinvitar(u: Usuario): Promise<void> {
    return this.mutate(async () => {
      await this.api.reinvitar(u.id);
      return `Invitación enviada otra vez a ${u.email}.`;
    });
  }

  protected activar(u: Usuario, active: boolean): Promise<void> {
    this.confirmar.set(null);
    return this.mutate(async () => {
      await this.api.updateUsuario(u.id, { version: u.version, active });
      return active ? `${u.nombre} ya puede entrar.` : `${u.nombre} ya no puede entrar.`;
    });
  }

  private async mutate(action: () => Promise<string>): Promise<void> {
    this.busy.set(true);
    this.problem.set(null);
    this.notice.set(null);
    try {
      this.notice.set(await action());
      await this.pager.reload();
    } catch (e) {
      this.problem.set(this.errors.report(e));
    } finally {
      this.busy.set(false);
    }
  }
}

function vacio() {
  return { nombre: '', email: '', rol: 'admin' as Rol, tenant_id: '' };
}
