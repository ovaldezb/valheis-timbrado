/**
 * Puerto de autenticación: lo que la consola necesita de Cognito, sin depender de Amplify. La
 * implementación real está en amplify-auth-gateway.ts; las pruebas usan un doble.
 */

/** Paso siguiente del inicio de sesión. */
export type SignInStep =
  | { readonly kind: 'done' }
  | { readonly kind: 'newPassword' }
  | { readonly kind: 'totpSetup'; readonly secret: string; readonly uri: string }
  | { readonly kind: 'totpCode' };

/** Credenciales temporales del rol de la consola (identity pool). */
export interface AwsCredentials {
  readonly accessKeyId: string;
  readonly secretAccessKey: string;
  readonly sessionToken: string;
}

export abstract class AuthGateway {
  /** Correo del usuario con sesión, o null. */
  abstract currentUser(): Promise<string | null>;
  abstract signIn(email: string, password: string): Promise<SignInStep>;
  /** Responde el reto actual: contraseña nueva o código TOTP. */
  abstract confirm(response: string): Promise<SignInStep>;
  abstract signOut(): Promise<void>;
  /** Credenciales vigentes; las renueva si hace falta. Falla si no hay sesión. */
  abstract credentials(): Promise<AwsCredentials>;
}

/** Error de autenticación con un mensaje para la persona (sin detalles internos). */
export class AuthError extends Error {
  override readonly name = 'AuthError';
}

const MESSAGES: Record<string, string> = {
  NotAuthorizedException: 'Correo o contraseña incorrectos.',
  UserNotFoundException: 'Correo o contraseña incorrectos.',
  CodeMismatchException:
    'El código no es correcto. Revisa la hora de tu teléfono y vuelve a intentar.',
  EnableSoftwareTokenMFAException:
    'El código no es correcto. Escanea el QR de nuevo y vuelve a intentar.',
  InvalidPasswordException:
    'La contraseña no cumple la política: 14 caracteres o más, con mayúsculas, minúsculas, números y símbolos.',
  PasswordResetRequiredException:
    'Debes restablecer tu contraseña. Pide a un operador que la reinicie.',
  UserNotConfirmedException: 'Tu usuario no está confirmado. Pide a un operador que lo revise.',
  LimitExceededException: 'Demasiados intentos. Espera unos minutos.',
  TooManyRequestsException: 'Demasiados intentos. Espera unos minutos.',
  ExpiredCodeException: 'La sesión de inicio expiró. Vuelve a empezar.',
};

/** Traduce un error de Cognito/Amplify a un AuthError con un mensaje claro. */
export function toAuthError(e: unknown): AuthError {
  if (e instanceof AuthError) {
    return e;
  }
  const name = typeof e === 'object' && e !== null && 'name' in e ? String(e.name) : '';
  return new AuthError(MESSAGES[name] ?? 'No se pudo iniciar sesión. Intenta de nuevo.');
}
