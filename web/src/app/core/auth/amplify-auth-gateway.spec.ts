import { CONFIG } from '../../../testing/fakes';

const auth = vi.hoisted(() => ({
  signIn: vi.fn(),
  confirmSignIn: vi.fn(),
  signOut: vi.fn(),
  getCurrentUser: vi.fn(),
  fetchAuthSession: vi.fn(),
}));
const configure = vi.hoisted(() => vi.fn());
const setKeyValueStorage = vi.hoisted(() => vi.fn());

vi.mock('aws-amplify', () => ({ Amplify: { configure } }));
vi.mock('aws-amplify/auth', () => auth);
vi.mock('aws-amplify/auth/cognito', () => ({
  cognitoUserPoolsTokenProvider: { setKeyValueStorage },
}));
vi.mock('aws-amplify/utils', () => ({ sessionStorage: 'session' }));

import { AmplifyAuthGateway } from './amplify-auth-gateway';

const step = (signInStep: string, extra: object = {}) => ({
  isSignedIn: false,
  nextStep: { signInStep, ...extra },
});

describe('AmplifyAuthGateway', () => {
  let gw: AmplifyAuthGateway;
  beforeEach(() => {
    vi.clearAllMocks();
    gw = new AmplifyAuthGateway(CONFIG);
  });

  it('configura Cognito sin invitados y con tokens en sessionStorage', () => {
    expect(configure).toHaveBeenCalledWith({
      Auth: {
        Cognito: {
          userPoolId: CONFIG.userPoolId,
          userPoolClientId: CONFIG.userPoolClientId,
          identityPoolId: CONFIG.identityPoolId,
          allowGuestAccess: false,
        },
      },
    });
    expect(setKeyValueStorage).toHaveBeenCalledWith('session');
  });

  it('traduce los pasos de Cognito', async () => {
    const getSetupUri = vi.fn(() => new URL('otpauth://totp/x?secret=S'));
    auth.signIn.mockResolvedValueOnce(step('CONFIRM_SIGN_IN_WITH_NEW_PASSWORD_REQUIRED'));
    expect(await gw.signIn('ana@example.com', 'p')).toEqual({ kind: 'newPassword' });
    auth.confirmSignIn.mockResolvedValueOnce(
      step('CONTINUE_SIGN_IN_WITH_TOTP_SETUP', {
        totpSetupDetails: { sharedSecret: 'S', getSetupUri },
      }),
    );
    expect(await gw.confirm('Nueva#2026')).toEqual({
      kind: 'totpSetup',
      secret: 'S',
      uri: 'otpauth://totp/x?secret=S',
    });
    expect(getSetupUri).toHaveBeenCalledWith('valheis-timbrado (pruebas)', 'ana@example.com');
    auth.confirmSignIn.mockResolvedValueOnce(step('DONE'));
    expect(await gw.confirm('123456')).toEqual({ kind: 'done' });
  });

  it('si Cognito pregunta el tipo de MFA responde TOTP', async () => {
    auth.signIn.mockResolvedValueOnce(step('CONTINUE_SIGN_IN_WITH_MFA_SETUP_SELECTION'));
    auth.confirmSignIn.mockResolvedValueOnce(step('CONFIRM_SIGN_IN_WITH_TOTP_CODE'));
    expect(await gw.signIn('ana@example.com', 'p')).toEqual({ kind: 'totpCode' });
    expect(auth.confirmSignIn).toHaveBeenCalledWith({ challengeResponse: 'TOTP' });
  });

  it('pasos no soportados y errores se vuelven AuthError', async () => {
    auth.signIn.mockResolvedValueOnce(step('CONFIRM_SIGN_IN_WITH_SMS_CODE'));
    await expect(gw.signIn('a@b.mx', 'p')).rejects.toMatchObject({ name: 'AuthError' });
    auth.signIn.mockRejectedValueOnce(
      Object.assign(new Error(), { name: 'LimitExceededException' }),
    );
    await expect(gw.signIn('a@b.mx', 'p')).rejects.toThrow('Demasiados intentos');
  });

  it('usuario actual, credenciales y salida global', async () => {
    auth.getCurrentUser.mockResolvedValueOnce({
      username: 'sub',
      signInDetails: { loginId: 'ana@example.com' },
    });
    expect(await gw.currentUser()).toBe('ana@example.com');
    auth.getCurrentUser.mockRejectedValueOnce(new Error('sin sesión'));
    expect(await gw.currentUser()).toBeNull();

    auth.fetchAuthSession.mockResolvedValueOnce({
      credentials: { accessKeyId: 'A', secretAccessKey: 'S', sessionToken: 'T' },
    });
    expect(await gw.credentials()).toEqual({
      accessKeyId: 'A',
      secretAccessKey: 'S',
      sessionToken: 'T',
    });
    auth.fetchAuthSession.mockResolvedValueOnce({});
    await expect(gw.credentials()).rejects.toThrow(/expiró/);

    auth.signOut.mockRejectedValueOnce(new Error('red')).mockResolvedValueOnce(undefined);
    await gw.signOut();
    expect(auth.signOut).toHaveBeenNthCalledWith(1, { global: true });
    expect(auth.signOut).toHaveBeenCalledTimes(2);
  });
});
