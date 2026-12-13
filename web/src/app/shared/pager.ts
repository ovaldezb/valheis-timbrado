import { signal } from '@angular/core';

import type { Page } from '../core/api/models';
import type { ErrorReporter, Problem } from './error-reporter';

/** Lista paginada por cursor ("Cargar más"). Sin dependencias de Angular más allá de signals. */
export class Pager<T> {
  private readonly _items = signal<readonly T[]>([]);
  private readonly _next = signal<string | null>(null);
  private readonly _loading = signal(false);
  private readonly _problem = signal<Problem | null>(null);
  private generation = 0;

  readonly items = this._items.asReadonly();
  readonly hasMore = () => this._next() !== null;
  readonly loading = this._loading.asReadonly();
  readonly problem = this._problem.asReadonly();

  constructor(
    private readonly fetchPage: (cursor: string | undefined) => Promise<Page<T>>,
    private readonly errors: ErrorReporter,
  ) {}

  /** Primera página (descarta lo anterior). */
  reload(): Promise<void> {
    this._items.set([]);
    this._next.set(null);
    return this.load(undefined, ++this.generation);
  }

  more(): Promise<void> {
    const cursor = this._next();
    return cursor ? this.load(cursor, this.generation) : Promise.resolve();
  }

  private async load(cursor: string | undefined, gen: number): Promise<void> {
    this._loading.set(true);
    this._problem.set(null);
    try {
      const page = await this.fetchPage(cursor);
      if (gen !== this.generation) {
        return; // llegó tarde: hubo un reload después
      }
      this._items.update((xs) => [...xs, ...page.items]);
      this._next.set(page.next_cursor ?? null);
    } catch (e) {
      if (gen === this.generation) {
        this._problem.set(this.errors.report(e));
      }
    } finally {
      if (gen === this.generation) {
        this._loading.set(false);
      }
    }
  }
}

/** Todas las páginas de un listado corto (RFC, clientes), para ordenarlo o elegir de él. */
export async function todas<T>(
  fetchPage: (q: { cursor?: string; limit: number }) => Promise<Page<T>>,
): Promise<readonly T[]> {
  const out: T[] = [];
  let cursor: string | undefined;
  do {
    const p: Page<T> = await fetchPage({ cursor, limit: 200 });
    out.push(...p.items);
    const siguiente = p.next_cursor ?? undefined;
    // Un cursor que no avanza no termina nunca: mejor fallar que congelar la página
    if (siguiente && siguiente === cursor) throw new Error('El listado no avanza');
    cursor = siguiente;
  } while (cursor);
  return out;
}
