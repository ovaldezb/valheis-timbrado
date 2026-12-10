import { CONFIG } from '../../testing/fakes';
import { loadConfig, parseConfig } from './config';

describe('parseConfig', () => {
  it('acepta una configuración válida y quita la diagonal final', () => {
    expect(parseConfig({ ...CONFIG, apiUrl: CONFIG.apiUrl + '/' })).toEqual(CONFIG);
  });

  it.each([
    ['no es objeto', null],
    ['stage desconocido', { ...CONFIG, stage: 'dev' }],
    [
      'api de otro stage',
      { ...CONFIG, apiUrl: 'https://abc.execute-api.us-east-1.amazonaws.com/produccion' },
    ],
    [
      'api por http',
      { ...CONFIG, apiUrl: 'http://abc.execute-api.us-east-1.amazonaws.com/pruebas' },
    ],
    ['api ajena', { ...CONFIG, apiUrl: 'https://evil.example/pruebas' }],
    ['user pool inválido', { ...CONFIG, userPoolId: 'x' }],
    ['identity pool faltante', { ...CONFIG, identityPoolId: undefined }],
    ['región inválida', { ...CONFIG, region: 'mars' }],
  ])('rechaza: %s', (_, raw) => {
    expect(() => parseConfig(raw)).toThrow(/config.json/);
  });
});

describe('loadConfig', () => {
  it('lee /config.json sin caché', async () => {
    const fetchFn = vi.fn(async () => new Response(JSON.stringify(CONFIG)));
    await expect(loadConfig(fetchFn as unknown as typeof fetch)).resolves.toEqual(CONFIG);
    expect(fetchFn).toHaveBeenCalledWith('/config.json', { cache: 'no-store' });
  });

  it('falla si no existe', async () => {
    const fetchFn = vi.fn(async () => new Response('', { status: 404 }));
    await expect(loadConfig(fetchFn as unknown as typeof fetch)).rejects.toThrow('404');
  });
});
