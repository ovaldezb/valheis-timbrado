import { InjectionToken } from '@angular/core';

/**
 * Configuración del ambiente. La genera el despliegue (`config.json`, a partir de los outputs del
 * stack), así el mismo build sirve para pruebas y producción.
 */
export interface RuntimeConfig {
  readonly stage: 'pruebas' | 'produccion';
  readonly region: string;
  readonly apiUrl: string;
  readonly userPoolId: string;
  readonly userPoolClientId: string;
  readonly identityPoolId: string;
}

export const RUNTIME_CONFIG = new InjectionToken<RuntimeConfig>('RUNTIME_CONFIG');

const REGION = /^[a-z]{2}-[a-z]+-\d$/;
const USER_POOL = /^[a-z]{2}-[a-z]+-\d_[A-Za-z0-9]+$/;
const IDENTITY_POOL = /^[a-z]{2}-[a-z]+-\d:[0-9a-f-]{36}$/;
const CLIENT = /^[a-z0-9]{20,40}$/;
const API = /^https:\/\/[a-z0-9]+\.execute-api\.[a-z0-9-]+\.amazonaws\.com\/(pruebas|produccion)$/;

/** Valida el JSON de configuración; falla con un mensaje claro en lugar de arrancar a medias. */
export function parseConfig(raw: unknown): RuntimeConfig {
  if (typeof raw !== 'object' || raw === null) {
    throw new Error('config.json no es un objeto');
  }
  const c = { ...(raw as Record<string, unknown>) };
  if (typeof c['apiUrl'] === 'string') {
    c['apiUrl'] = c['apiUrl'].replace(/\/+$/, '');
  }
  const text = (key: string, re: RegExp): string => {
    const v = c[key];
    if (typeof v !== 'string' || !re.test(v)) {
      throw new Error(`config.json: "${key}" falta o no es válido`);
    }
    return v;
  };
  const stage = text('stage', /^(pruebas|produccion)$/) as RuntimeConfig['stage'];
  const apiUrl = text('apiUrl', API);
  if (!apiUrl.endsWith('/' + stage)) {
    throw new Error('config.json: "apiUrl" no es del stage');
  }
  return {
    stage,
    region: text('region', REGION),
    apiUrl,
    userPoolId: text('userPoolId', USER_POOL),
    userPoolClientId: text('userPoolClientId', CLIENT),
    identityPoolId: text('identityPoolId', IDENTITY_POOL),
  };
}

/** Lee config.json sin caché (lo reescribe cada despliegue). */
export async function loadConfig(fetchFn: typeof fetch = fetch): Promise<RuntimeConfig> {
  const r = await fetchFn('/config.json', { cache: 'no-store' });
  if (!r.ok) {
    throw new Error(`No se pudo leer config.json (${r.status})`);
  }
  return parseConfig(await r.json());
}
