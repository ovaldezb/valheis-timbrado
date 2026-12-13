import { bootstrapApplication } from '@angular/platform-browser';

import { App } from '../app/app';
import { appConfig } from '../app/app.config';
import { SignedHttp } from '../app/core/api/signed-http';
import { AuthGateway, type AwsCredentials, type SignInStep } from '../app/core/auth/auth-gateway';
import type { RuntimeConfig } from '../app/core/config';
import { DemoHttp } from './servidor';

/**
 * Entrada de `pnpm demo`: la consola completa con datos simulados, sin Cognito ni API. Con
 * `?rol=cliente` se ve como el administrador de un cliente. No se incluye en el build de producción, que entra por src/main.ts.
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

// El rol elegido se queda aunque se recargue otra página
const pedido = new URLSearchParams(location.search).get('rol');
if (pedido) sessionStorage.setItem('demo-rol', pedido);
const cliente = sessionStorage.getItem('demo-rol') === 'cliente';

const base = appConfig(CONFIG);
bootstrapApplication(App, {
  providers: [
    ...base.providers,
    { provide: AuthGateway, useClass: DemoAuth },
    { provide: SignedHttp, useValue: new DemoHttp(cliente) },
  ],
})
  .then(() => {
    const aviso = document.createElement('p');
    aviso.className =
      'fixed right-4 bottom-4 z-50 rounded-box bg-warning px-3 py-2 text-sm font-medium text-warning-content shadow-md';
    aviso.textContent = 'Datos simulados. ';
    const otro = document.createElement('a');
    otro.className = 'underline';
    otro.href = cliente ? '/?rol=super' : '/?rol=cliente';
    otro.textContent = cliente ? 'Ver como super administrador' : 'Ver como cliente';
    aviso.append(otro);
    document.body.append(aviso);
  })
  .catch((e: unknown) => console.error(e));
