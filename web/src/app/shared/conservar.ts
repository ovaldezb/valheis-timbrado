import { linkedSignal, type Resource, type Signal } from '@angular/core';

/**
 * Último valor de un resource mientras carga el siguiente: al cambiar un filtro la pantalla se queda
 * como estaba en lugar de parpadear. Con un error se limpia, para no mostrar datos de otro filtro.
 */
export function conservar<T>(r: Resource<T | undefined>): Signal<T | undefined> {
  return linkedSignal<{ v: T | undefined; error: boolean }, T | undefined>({
    source: () => ({ v: r.hasValue() ? r.value() : undefined, error: !!r.error() }),
    computation: ({ v, error }, previo) => v ?? (error ? undefined : previo?.value),
  }).asReadonly();
}
