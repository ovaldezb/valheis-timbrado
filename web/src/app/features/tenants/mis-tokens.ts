import { Component, inject } from '@angular/core';

import { SesionStore } from '../../core/auth/sesion-store';
import { TenantTokens } from './tenant-tokens';

/** Los tokens del cliente que entró. */
@Component({
  selector: 'app-mis-tokens',
  imports: [TenantTokens],
  template: `
    <header class="mb-8">
      <h1 class="page-title">
        <i class="ri-key-2-line text-primary" aria-hidden="true"></i> Tokens
      </h1>
      <p class="mt-1 max-w-prose text-base-content/75">
        Con un token tu sistema timbra por la API. Puedes tener hasta 3 activos: para cambiar uno
        sin dejar de timbrar, emite el nuevo, ponlo en tu sistema y después revoca el anterior.
      </p>
    </header>
    @if (sesion.tenant(); as t) {
      <app-tenant-tokens [tenantId]="t.id" />
    }
  `,
})
export class MisTokens {
  protected readonly sesion = inject(SesionStore);
}
