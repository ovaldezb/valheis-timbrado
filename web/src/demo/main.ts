import { bootstrapApplication } from '@angular/platform-browser';

import { App } from '../app/app';
import { appConfig } from '../app/app.config';
import { SignedHttp } from '../app/core/api/signed-http';
import { AuthGateway, type AwsCredentials, type SignInStep } from '../app/core/auth/auth-gateway';
import type { RuntimeConfig } from '../app/core/config';
import { EMISORES, TENANTS, eventos, resumen, tendencia } from './datos';

/**
 * Entrada de `pnpm demo`: la consola completa con datos simulados, sin Cognito ni API. No se incluye
 * en el build de producción, que entra por src/main.ts.
 */
const CONFIG: RuntimeConfig = {
  stage: 'pruebas',
  region: 'us-east-1',
  apiUrl: 'https://demo.execute-api.us-east-1.amazonaws.com/pruebas',
  userPoolId: 'us-east-1_demo',
  userPoolClientId: 'demodemodemodemodemodemo',
  identityPoolId: 'us-east-1:00000000-0000-0000-0000-000000000000',
};

class DemoAuth extends AuthGateway {
  private user: string | null = 'demo@localhost';
  async currentUser(): Promise<string | null> {
    return this.user;
  }
  async signIn(): Promise<SignInStep> {
    this.user = 'demo@localhost';
    return { kind: 'done' };
  }
  async confirm(): Promise<SignInStep> {
    return { kind: 'done' };
  }
  async signOut(): Promise<void> {
    this.user = null;
  }
  async credentials(): Promise<AwsCredentials> {
    return { accessKeyId: 'demo', secretAccessKey: 'demo', sessionToken: 'demo' };
  }
}

class DemoHttp extends SignedHttp {
  async fetch(url: string, init: RequestInit): Promise<Response> {
    await new Promise((r) => setTimeout(r, 350));
    const u = new URL(url);
    const ruta = u.pathname.replace(/^.*\/v1\/admin/, '');
    const cuerpo = init.method === 'GET' ? this.leer(ruta, u.searchParams) : undefined;
    return cuerpo === undefined
      ? json(init.method === 'GET' ? 404 : 403, {
          error: {
            type: 'not_found',
            code: 'demo',
            message: 'El modo demo solo muestra las pantallas principales y no guarda cambios.',
          },
        })
      : json(200, cuerpo);
  }

  private leer(ruta: string, q: URLSearchParams): unknown {
    const ahora = Date.now();
    const from = Date.parse(q.get('from') ?? '');
    const to = Date.parse(q.get('to') ?? '');
    switch (ruta) {
      case '/pac/saldo':
        return {
          timbres_disponibles: 8450,
          timbres_usados: 21550,
          ilimitado: false,
          consultado_at: new Date(ahora).toISOString(),
        };
      case '/operacion/tendencia':
        return tendencia(from, to, q.get('por') === 'hora' ? 'hora' : 'dia');
      case '/operacion/resumen':
        return resumen(from, to);
      case '/operacion/eventos':
        return { items: eventos(ahora) };
      case '/tenants':
        return { items: TENANTS };
      case '/emisores':
        return { items: EMISORES };
      case '/auditoria':
        return { items: [] };
    }
    return undefined;
  }
}

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const base = appConfig(CONFIG);
bootstrapApplication(App, {
  providers: [
    ...base.providers,
    { provide: AuthGateway, useClass: DemoAuth },
    { provide: SignedHttp, useClass: DemoHttp },
  ],
})
  .then(() => {
    const aviso = document.createElement('p');
    aviso.className =
      'fixed right-4 bottom-4 z-50 rounded-box bg-warning px-3 py-2 text-sm font-medium text-warning-content shadow-md';
    aviso.textContent = 'Datos simulados';
    document.body.append(aviso);
  })
  .catch((e: unknown) => console.error(e));
