import { FakeAuthGateway } from '../../../testing/fakes';
import { Aws4SignedHttp } from './signed-http';

describe('Aws4SignedHttp', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('firma con SigV4 (execute-api, región) y el token de sesión', async () => {
    const gw = new FakeAuthGateway();
    gw.user = 'ana@example.com';
    const seen: Request[] = [];
    vi.stubGlobal('fetch', async (r: Request) => {
      seen.push(r);
      return new Response('{}');
    });
    await new Aws4SignedHttp(gw, 'us-east-1').fetch(
      'https://abc.execute-api.us-east-1.amazonaws.com/pruebas/v1/admin/pac/saldo',
      {
        method: 'GET',
      },
    );
    const h = seen[0].headers;
    expect(h.get('authorization')).toMatch(
      /^AWS4-HMAC-SHA256 Credential=AK\/\d{8}\/us-east-1\/execute-api\/aws4_request/,
    );
    expect(h.get('x-amz-security-token')).toBe('ST');
  });

  it('sin sesión no envía nada', async () => {
    const fetchSpy = vi.fn();
    vi.stubGlobal('fetch', fetchSpy);
    await expect(
      new Aws4SignedHttp(new FakeAuthGateway(), 'us-east-1').fetch('https://x', {}),
    ).rejects.toThrow(/sesión/);
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});
