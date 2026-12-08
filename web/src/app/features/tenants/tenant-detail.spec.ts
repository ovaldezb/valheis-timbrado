import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { FakeAuthGateway } from '../../../testing/fakes';
import { AdminApi } from '../../core/api/admin-api';
import { ApiError } from '../../core/api/api-error';
import type { Tenant, Token } from '../../core/api/models';
import { AuthGateway } from '../../core/auth/auth-gateway';
import { TenantDetail } from './tenant-detail';

const TENANT: Tenant = {
  id: 'cliente-erp',
  name: 'Cliente ERP',
  emisores: ['EKU9003173C9'],
  active: true,
  version: 2,
};
const TOKEN: Token = { last4: 'x9Qa', active: true, created_at: '2026-12-01T10:00:00Z' };
const VALOR = 'vht_' + 'A'.repeat(39) + 'x9Qa';

describe('TenantDetail', () => {
  let api: Record<string, ReturnType<typeof vi.fn>>;

  async function settle(f: { whenStable(): Promise<unknown> }) {
    await f.whenStable();
    await new Promise((r) => setTimeout(r));
    await f.whenStable();
  }

  async function render() {
    const f = TestBed.createComponent(TenantDetail);
    f.componentRef.setInput('id', 'cliente-erp');
    await settle(f);
    return f;
  }

  function click(el: HTMLElement, text: string): void {
    const b = [...el.querySelectorAll('button')].find((x) => x.textContent?.trim() === text);
    if (!b) throw new Error(`sin botón "${text}"`);
    b.click();
  }

  beforeEach(() => {
    api = {
      getTenant: vi.fn().mockResolvedValue(TENANT),
      listTokens: vi.fn().mockResolvedValue({ items: [TOKEN] }),
      issueToken: vi.fn().mockResolvedValue({ ...TOKEN, token: VALOR }),
      revokeToken: vi.fn().mockResolvedValue(undefined),
      updateTenant: vi.fn(),
    };
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: AdminApi, useValue: api },
        { provide: AuthGateway, useValue: new FakeAuthGateway() },
      ],
    });
  });

  it('muestra el token emitido una sola vez', async () => {
    const f = await render();
    const el: HTMLElement = f.nativeElement;
    expect(el.textContent).toContain('…x9Qa');
    click(el, 'Emitir token');
    await settle(f);
    expect(api['issueToken']).toHaveBeenCalledWith('cliente-erp');
    expect(el.querySelector('.secret')?.textContent).toBe(VALOR);
    expect(api['listTokens']).toHaveBeenCalledTimes(2);
    click(el, 'Ya lo guardé');
    await settle(f);
    expect(el.textContent).not.toContain(VALOR);
  });

  it('revocar pide confirmación', async () => {
    const f = await render();
    const el: HTMLElement = f.nativeElement;
    click(el, 'Revocar');
    await settle(f);
    expect(api['revokeToken']).not.toHaveBeenCalled();
    click(el, 'Cancelar');
    await settle(f);
    click(el, 'Revocar');
    await settle(f);
    click(el, 'Sí, revocar');
    await settle(f);
    expect(api['revokeToken']).toHaveBeenCalledWith('cliente-erp', 'x9Qa');
  });

  it('guarda con la versión actual y muestra un conflicto', async () => {
    api['updateTenant'].mockRejectedValue(
      new ApiError(409, 'conflict', 'version_conflict', 'Otro operador cambió el tenant'),
    );
    const f = await render();
    const el: HTMLElement = f.nativeElement;
    const name = el.querySelector<HTMLInputElement>('#name')!;
    expect(name.value).toBe('Cliente ERP');
    name.value = 'Cliente ERP S.A.';
    name.dispatchEvent(new Event('input'));
    el.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    await settle(f);
    expect(api['updateTenant']).toHaveBeenCalledWith('cliente-erp', {
      version: 2,
      name: 'Cliente ERP S.A.',
      emisores: ['EKU9003173C9'],
      active: true,
    });
    expect(el.textContent).toContain('Otro operador cambió el tenant');
    expect(api['getTenant']).toHaveBeenCalledTimes(2);
  });
});
