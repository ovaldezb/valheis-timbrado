import { Amplify } from 'aws-amplify';
import {
  confirmSignIn,
  fetchAuthSession,
  getCurrentUser,
  signIn,
  signOut,
  type SignInOutput,
} from 'aws-amplify/auth';
import { cognitoUserPoolsTokenProvider } from 'aws-amplify/auth/cognito';
import { sessionStorage } from 'aws-amplify/utils';

import type { RuntimeConfig } from '../config';
import {
  AuthError,
  AuthGateway,
  toAuthError,
  type AwsCredentials,
  type SignInStep,
} from './auth-gateway';

/** Cognito con Amplify v6. Los tokens viven en sessionStorage: se van al cerrar la pestaña. */
export class AmplifyAuthGateway extends AuthGateway {
  private email = '';

  constructor(private readonly config: RuntimeConfig) {
    super();
    Amplify.configure({
      Auth: {
        Cognito: {
          userPoolId: config.userPoolId,
          userPoolClientId: config.userPoolClientId,
          identityPoolId: config.identityPoolId,
          allowGuestAccess: false,
        },
      },
    });
    cognitoUserPoolsTokenProvider.setKeyValueStorage(sessionStorage);
  }

  async currentUser(): Promise<string | null> {
    try {
      const u = await getCurrentUser();
      return u.signInDetails?.loginId ?? u.username;
    } catch {
      return null;
    }
  }

  async signIn(email: string, password: string): Promise<SignInStep> {
    try {
      this.email = email;
      return await this.step(await signIn({ username: email, password }));
    } catch (e) {
      throw toAuthError(e);
    }
  }

  async confirm(response: string): Promise<SignInStep> {
    try {
      return await this.step(await confirmSignIn({ challengeResponse: response }));
    } catch (e) {
      throw toAuthError(e);
    }
  }

  async signOut(): Promise<void> {
    // global: revoca el refresh token en Cognito, no solo borra la sesión local
    await signOut({ global: true }).catch(() => signOut());
  }

  async credentials(): Promise<AwsCredentials> {
    const { credentials } = await fetchAuthSession();
    if (!credentials?.sessionToken) {
      throw new AuthError('La sesión expiró. Vuelve a iniciar sesión.');
    }
    return {
      accessKeyId: credentials.accessKeyId,
      secretAccessKey: credentials.secretAccessKey,
      sessionToken: credentials.sessionToken,
    };
  }

  private async step(out: SignInOutput): Promise<SignInStep> {
    const next = out.nextStep;
    switch (next.signInStep) {
      case 'DONE':
        return { kind: 'done' };
      case 'CONFIRM_SIGN_IN_WITH_NEW_PASSWORD_REQUIRED':
        return { kind: 'newPassword' };
      case 'CONTINUE_SIGN_IN_WITH_TOTP_SETUP': {
        const issuer = `valheis-timbrado (${this.config.stage})`;
        return {
          kind: 'totpSetup',
          secret: next.totpSetupDetails.sharedSecret,
          uri: next.totpSetupDetails.getSetupUri(issuer, this.email || undefined).toString(),
        };
      }
      case 'CONFIRM_SIGN_IN_WITH_TOTP_CODE':
        return { kind: 'totpCode' };
      case 'CONTINUE_SIGN_IN_WITH_MFA_SETUP_SELECTION':
      case 'CONTINUE_SIGN_IN_WITH_MFA_SELECTION':
        // El user pool solo tiene TOTP: si Cognito pregunta, se responde TOTP y se sigue
        return this.step(await confirmSignIn({ challengeResponse: 'TOTP' }));
      default:
        throw new AuthError(`Paso de inicio de sesión no soportado: ${next.signInStep}`);
    }
  }
}
