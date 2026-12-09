import {
  AuthError,
  AuthGateway,
  type AwsCredentials,
  type SignInStep,
} from '../app/core/auth/auth-gateway';
import { SignedHttp } from '../app/core/api/signed-http';
import type { RuntimeConfig } from '../app/core/config';

export const CONFIG: RuntimeConfig = {
  stage: 'pruebas',
  region: 'us-east-1',
  apiUrl: 'https://abc123defg.execute-api.us-east-1.amazonaws.com/pruebas',
  userPoolId: 'us-east-1_AbCdEf123',
  userPoolClientId: 'a1b2c3d4e5f6g7h8i9j0k1l2m3',
  identityPoolId: 'us-east-1:11111111-2222-3333-4444-555555555555',
};

/** Cognito simulado: cada llamada devuelve el siguiente paso programado. */
export class FakeAuthGateway extends AuthGateway {
  user: string | null = null;
  steps: (SignInStep | Error)[] = [];
  calls: string[] = [];
  signOutFails = false;

  async currentUser(): Promise<string | null> {
    return this.user;
  }
  async signIn(email: string): Promise<SignInStep> {
    this.calls.push(`signIn:${email}`);
    return this.next();
  }
  async confirm(response: string): Promise<SignInStep> {
    this.calls.push(`confirm:${response}`);
    return this.next();
  }
  async signOut(): Promise<void> {
    this.calls.push('signOut');
    if (this.signOutFails) throw new Error('red caída');
  }
  async credentials(): Promise<AwsCredentials> {
    if (!this.user) throw new AuthError('La sesión expiró. Vuelve a iniciar sesión.');
    return { accessKeyId: 'AK', secretAccessKey: 'SK', sessionToken: 'ST' };
  }
  private next(): SignInStep {
    const s = this.steps.shift();
    if (!s) throw new Error('sin pasos programados');
    if (s instanceof Error) throw s;
    return s;
  }
}

export interface Recorded {
  url: string;
  method: string;
  body: unknown;
  headers: Record<string, string>;
}

/** HTTP firmado simulado: registra la petición y responde lo programado. */
export class FakeSignedHttp extends SignedHttp {
  requests: Recorded[] = [];
  responses: (Response | Error)[] = [];

  async fetch(url: string, init: RequestInit): Promise<Response> {
    this.requests.push({
      url,
      method: String(init.method),
      body: init.body === undefined ? undefined : JSON.parse(String(init.body)),
      headers: { ...(init.headers as Record<string, string>) },
    });
    const r = this.responses.shift() ?? json(200, {});
    if (r instanceof Error) throw r;
    return r;
  }
}

export function json(
  status: number,
  body: unknown,
  headers: Record<string, string> = {},
): Response {
  return new Response(status === 204 ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  });
}

/** Espera a que terminen promesas y renders. */
export async function settle(f: { whenStable(): Promise<unknown> }): Promise<void> {
  await f.whenStable();
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
}

export function typeInto(root: HTMLElement, selector: string, value: string): void {
  const el = root.querySelector<HTMLInputElement | HTMLSelectElement>(selector);
  if (!el) throw new Error(`sin ${selector}`);
  el.value = value;
  // Como el navegador: input siempre; en un select, también change
  el.dispatchEvent(new Event('input'));
  if (el instanceof HTMLSelectElement) el.dispatchEvent(new Event('change'));
}

export function clickButton(root: HTMLElement, text: string, index = 0): void {
  const b = [...root.querySelectorAll('button')].filter((x) => x.textContent?.trim() === text)[
    index
  ];
  if (!b) throw new Error(`sin botón "${text}"`);
  b.click();
}

export function submitForm(root: HTMLElement, index = 0): void {
  root.querySelectorAll('form')[index].dispatchEvent(new Event('submit', { cancelable: true }));
}
