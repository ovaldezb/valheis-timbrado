import type { FieldError } from './models';

export type ErrorType =
  | 'authentication'
  | 'authorization'
  | 'validation'
  | 'not_found'
  | 'conflict'
  | 'pac'
  | 'unavailable'
  | 'internal'
  | 'network';

/** Error de la API con la forma del contrato ({error: {type, code, message, fields}}). */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly type: ErrorType,
    readonly code: string,
    message: string,
    readonly fields: readonly FieldError[] = [],
    readonly correlationId: string | null = null,
  ) {
    super(message);
  }

  /** La sesión ya no sirve (credenciales vencidas o rol revocado). */
  get sessionExpired(): boolean {
    return this.status === 401 || this.code === 'session_expired';
  }

  static async from(r: Response): Promise<ApiError> {
    const cid = r.headers.get('X-Correlation-Id');
    let body: unknown = null;
    try {
      body = await r.json();
    } catch {
      // API Gateway a veces responde texto o un JSON con "message"
    }
    const e = (body as { error?: Record<string, unknown> } | null)?.error;
    if (e && typeof e['type'] === 'string' && typeof e['message'] === 'string') {
      const fields = Array.isArray(e['fields']) ? (e['fields'] as FieldError[]) : [];
      return new ApiError(
        r.status,
        e['type'] as ErrorType,
        String(e['code'] ?? ''),
        e['message'],
        fields,
        cid,
      );
    }
    // Errores de API Gateway (firma, política de recurso): {"message": "..."}
    const raw = (body as { message?: unknown } | null)?.message;
    if (typeof raw === 'string' && /expired/i.test(raw)) {
      return new ApiError(
        r.status,
        'authentication',
        'session_expired',
        gatewayMessage(401),
        [],
        cid,
      );
    }
    return new ApiError(
      r.status,
      gatewayType(r.status),
      `http_${r.status}`,
      gatewayMessage(r.status),
      [],
      cid,
    );
  }
}

function gatewayType(status: number): ErrorType {
  if (status === 401) return 'authentication';
  if (status === 403) return 'authorization';
  if (status === 404) return 'not_found';
  if (status === 429 || status >= 500) return 'unavailable';
  return 'internal';
}

function gatewayMessage(status: number): string {
  switch (status) {
    case 401:
      return 'La sesión expiró. Vuelve a iniciar sesión.';
    case 403:
      return 'No tienes permiso para esta operación (o la firma de la petición no es válida).';
    case 429:
      return 'Demasiadas peticiones. Espera un momento.';
    default:
      return status >= 500
        ? 'El servicio no está disponible. Intenta de nuevo.'
        : `Error ${status}.`;
  }
}
