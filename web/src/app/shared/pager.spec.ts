import { TestBed } from '@angular/core/testing';

import { FakeAuthGateway } from '../../testing/fakes';
import { AdminApi } from '../core/api/admin-api';
import { ApiError } from '../core/api/api-error';
import type { Page } from '../core/api/models';
import { AuthGateway } from '../core/auth/auth-gateway';
import { ErrorReporter } from './error-reporter';
import { Pager, todas } from './pager';

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

describe('todas', () => {
  it('junta las páginas y no se queda dando vueltas con un cursor repetido', async () => {
    const paginas = vi
      .fn()
      .mockResolvedValueOnce({ items: [1], next_cursor: 'c2' })
      .mockResolvedValueOnce({ items: [2], next_cursor: null });
    expect(await todas(paginas)).toEqual([1, 2]);
    expect(paginas).toHaveBeenLastCalledWith({ cursor: 'c2', limit: 200 });
    await expect(todas(async () => ({ items: [1], next_cursor: 'c2' }))).rejects.toThrow();
  });
});

describe('Pager', () => {
  let errors: ErrorReporter;
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        { provide: AuthGateway, useValue: new FakeAuthGateway() },
        { provide: AdminApi, useValue: {} },
      ],
    });
    errors = TestBed.inject(ErrorReporter);
  });

  it('acumula páginas hasta que no hay cursor', async () => {
    const pages: Record<string, Page<number>> = {
      '': { items: [1, 2], next_cursor: 'c2' },
      c2: { items: [3] },
    };
    const fetch = vi.fn(async (c: string | undefined) => pages[c ?? '']);
    const p = new Pager(fetch, errors);
    await p.reload();
    expect([p.items(), p.hasMore()]).toEqual([[1, 2], true]);
    await p.more();
    expect([p.items(), p.hasMore()]).toEqual([[1, 2, 3], false]);
    await p.more();
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it('descarta respuestas de una búsqueda anterior', async () => {
    const vieja = deferred<Page<string>>();
    const fetch = vi
      .fn()
      .mockReturnValueOnce(vieja.promise)
      .mockResolvedValueOnce({ items: ['nueva'] });
    const p = new Pager<string>(fetch, errors);
    const primera = p.reload();
    await p.reload();
    vieja.resolve({ items: ['vieja'] });
    await primera;
    expect(p.items()).toEqual(['nueva']);
  });

  it('muestra el error', async () => {
    const p = new Pager<number>(async () => {
      throw new ApiError(503, 'unavailable', 'x', 'No disponible');
    }, errors);
    await p.reload();
    expect(p.problem()?.message).toBe('No disponible');
    expect(p.loading()).toBe(false);
  });
});
