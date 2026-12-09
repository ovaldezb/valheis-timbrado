import { AwsClient } from 'aws4fetch';

import { AuthGateway } from '../auth/auth-gateway';

/** Envía una petición HTTP firmada con las credenciales de la sesión. */
export abstract class SignedHttp {
  abstract fetch(url: string, init: RequestInit): Promise<Response>;
}

/** SigV4 (servicio execute-api) con aws4fetch; las credenciales las renueva el AuthGateway. */
export class Aws4SignedHttp extends SignedHttp {
  constructor(
    private readonly auth: AuthGateway,
    private readonly region: string,
  ) {
    super();
  }

  async fetch(url: string, init: RequestInit): Promise<Response> {
    const c = await this.auth.credentials();
    const client = new AwsClient({
      accessKeyId: c.accessKeyId,
      secretAccessKey: c.secretAccessKey,
      sessionToken: c.sessionToken,
      service: 'execute-api',
      region: this.region,
      retries: 0,
    });
    return client.fetch(url, init);
  }
}
