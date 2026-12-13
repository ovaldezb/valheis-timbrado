import { Service, inject } from '@angular/core';

import { AuthError } from '../auth/auth-gateway';
import { RUNTIME_CONFIG } from '../config';
import { ApiError } from './api-error';
import type {
  Alcance,
  AuditQuery,
  AuditRecord,
  Certificado,
  Corte,
  CsdUpload,
  Emisor,
  EmisorCreate,
  EmisorPatch,
  EstadoCuenta,
  Evento,
  EventosQuery,
  IssuedToken,
  Page,
  Plantilla,
  PlantillaCreate,
  PlantillaPatch,
  Reporte,
  ResumenOperacion,
  Saldo,
  Serie,
  Tarifa,
  TarifaInput,
  Tendencia,
  Tenant,
  TenantCreate,
  TenantPatch,
  Token,
  Usuario,
  UsuarioCreate,
  UsuarioPatch,
  Yo,
} from './models';
import { SignedHttp } from './signed-http';

type Query = Record<string, string | number | boolean | undefined | null>;

/** Cliente de /v1/admin/* (contrato de la spec 003). Una función por operación. */
@Service()
export class AdminApi {
  private readonly http = inject(SignedHttp);
  private readonly base = inject(RUNTIME_CONFIG).apiUrl + '/v1/admin';

  // --- Sesión, usuarios y reportes (spec 013) ---
  async getYo(): Promise<Yo> {
    return this.get('/yo');
  }
  async listUsuarios(q: { cursor?: string; limit?: number } = {}): Promise<Page<Usuario>> {
    return this.get('/usuarios', q);
  }
  /** `invitado` es falso si la persona ya tenía cuenta: no se le envía otro correo. */
  async createUsuario(body: UsuarioCreate): Promise<Usuario & { readonly invitado: boolean }> {
    return this.send('POST', '/usuarios', body);
  }
  async updateUsuario(id: string, body: UsuarioPatch): Promise<Usuario> {
    return this.send('PATCH', `/usuarios/${seg(id)}`, body);
  }
  async reinvitar(id: string): Promise<void> {
    return this.send('POST', `/usuarios/${seg(id)}/invitacion`);
  }
  async getReporte(from: string, to: string, alcance: Alcance = {}): Promise<Reporte> {
    return this.get('/reportes/timbrado', { from, to, ...alcance });
  }

  // --- Emisores ---
  listEmisores(
    q: { cursor?: string; limit?: number; active?: boolean } = {},
  ): Promise<Page<Emisor>> {
    return this.get('/emisores', q);
  }
  async getEmisor(rfc: string): Promise<Emisor> {
    return this.get(`/emisores/${seg(rfc)}`);
  }
  async createEmisor(body: EmisorCreate): Promise<Emisor> {
    return this.send('POST', '/emisores', body);
  }
  async updateEmisor(rfc: string, body: EmisorPatch): Promise<Emisor> {
    return this.send('PATCH', `/emisores/${seg(rfc)}`, body);
  }
  async listCsd(rfc: string): Promise<Page<Certificado>> {
    return this.get(`/emisores/${seg(rfc)}/csd`);
  }
  async uploadCsd(rfc: string, body: CsdUpload): Promise<Certificado> {
    return this.send('POST', `/emisores/${seg(rfc)}/csd`, body);
  }
  async disableCsd(rfc: string, numero: string): Promise<void> {
    return this.send('DELETE', `/emisores/${seg(rfc)}/csd/${seg(numero)}`);
  }
  listPlantillas(
    rfc: string,
    q: { cursor?: string; limit?: number } = {},
  ): Promise<Page<Plantilla>> {
    return this.get(`/emisores/${seg(rfc)}/plantillas`, q);
  }
  async createPlantilla(rfc: string, body: PlantillaCreate): Promise<Plantilla> {
    return this.send('POST', `/emisores/${seg(rfc)}/plantillas`, body);
  }
  async updatePlantilla(rfc: string, clave: string, body: PlantillaPatch): Promise<Plantilla> {
    return this.send('PATCH', `/emisores/${seg(rfc)}/plantillas/${seg(clave)}`, body);
  }
  async listSeries(rfc: string): Promise<Page<Serie>> {
    return this.get(`/emisores/${seg(rfc)}/series`);
  }
  async setFolioInicial(rfc: string, serie: string, folio: number): Promise<Serie> {
    return this.send('PUT', `/emisores/${seg(rfc)}/series/${seg(serie)}/folio-inicial`, { folio });
  }

  // --- Tenants y tokens ---
  async listTenants(q: { cursor?: string; limit?: number } = {}): Promise<Page<Tenant>> {
    return this.get('/tenants', q);
  }
  async getTenant(id: string): Promise<Tenant> {
    return this.get(`/tenants/${seg(id)}`);
  }
  async createTenant(body: TenantCreate): Promise<Tenant> {
    return this.send('POST', '/tenants', body);
  }
  async updateTenant(id: string, body: TenantPatch): Promise<Tenant> {
    return this.send('PATCH', `/tenants/${seg(id)}`, body);
  }
  async listTokens(id: string): Promise<Page<Token>> {
    return this.get(`/tenants/${seg(id)}/tokens`);
  }
  async issueToken(id: string): Promise<IssuedToken> {
    return this.send('POST', `/tenants/${seg(id)}/tokens`);
  }
  async revokeToken(id: string, last4: string): Promise<void> {
    return this.send('DELETE', `/tenants/${seg(id)}/tokens/${seg(last4)}`);
  }

  // --- Auditoría y PAC ---
  async listAudit(q: AuditQuery = {}): Promise<Page<AuditRecord>> {
    return this.get('/auditoria', { ...q });
  }
  async getSaldo(): Promise<Saldo> {
    return this.get('/pac/saldo');
  }

  // --- Operación y facturación (spec 007) ---
  async getResumenOperacion(from: string, to: string): Promise<ResumenOperacion> {
    return this.get('/operacion/resumen', { from, to });
  }
  /** Serie por día (hasta 92) o por hora (hasta 7 días), spec 012. */
  async getTendencia(
    from: string,
    to: string,
    por: 'dia' | 'hora',
    alcance: Alcance = {},
  ): Promise<Tendencia> {
    return this.get('/operacion/tendencia', { from, to, por, ...alcance });
  }
  async listEventos(q: EventosQuery = {}): Promise<Page<Evento>> {
    return this.get('/operacion/eventos', { ...q });
  }
  async listTarifas(id: string): Promise<Page<Tarifa>> {
    return this.get(`/tenants/${seg(id)}/tarifas`);
  }
  async setTarifa(id: string, body: TarifaInput): Promise<Tarifa> {
    return this.send('PUT', `/tenants/${seg(id)}/tarifas`, body);
  }
  async getFacturacion(periodo: string): Promise<EstadoCuenta> {
    return this.get(`/facturacion/${seg(periodo)}`);
  }
  async cerrarPeriodo(periodo: string): Promise<Corte> {
    return this.send('POST', `/facturacion/${seg(periodo)}/cierre`);
  }
  /** CSV de los timbres facturables del tenant en el mes (UTF-8 con BOM). */
  async detalleFacturable(periodo: string, id: string): Promise<Blob> {
    const r = await this.fetch(
      'GET',
      `/facturacion/${seg(periodo)}/tenants/${seg(id)}/detalle`,
      'text/csv',
    );
    return r.blob();
  }

  private get<T>(path: string, q: Query = {}): Promise<T> {
    return this.request<T>('GET', path + query(q));
  }

  private send<T>(
    method: 'POST' | 'PUT' | 'PATCH' | 'DELETE',
    path: string,
    body?: unknown,
  ): Promise<T> {
    return this.request<T>(method, path, body);
  }

  private async request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const r = await this.fetch(method, path, 'application/json', body);
    if (r.status === 204) {
      return undefined as T;
    }
    return (await r.json()) as T;
  }

  /** Petición firmada; errores de red, de sesión y de la API como ApiError. */
  private async fetch(
    method: string,
    path: string,
    accept: string,
    body?: unknown,
  ): Promise<Response> {
    const init: RequestInit = {
      method,
      headers: { Accept: accept },
      cache: 'no-store',
    };
    if (body !== undefined) {
      init.headers = { ...init.headers, 'Content-Type': 'application/json' };
      init.body = JSON.stringify(body);
    }
    let r: Response;
    try {
      r = await this.http.fetch(this.base + path, init);
    } catch (e) {
      if (e instanceof ApiError) throw e;
      if (e instanceof AuthError) {
        throw new ApiError(401, 'authentication', 'session_expired', e.message);
      }
      throw new ApiError(
        0,
        'network',
        'network',
        'No hay conexión con la API. Revisa tu red e intenta de nuevo.',
      );
    }
    if (!r.ok) {
      throw await ApiError.from(r);
    }
    return r;
  }
}

/** Un segmento de ruta: nunca puede introducir "/" ni subir de nivel con "." o "..". */
function seg(v: string): string {
  if (v === '' || v === '.' || v === '..') {
    throw new ApiError(0, 'validation', 'invalid_path', 'Identificador no válido.');
  }
  return encodeURIComponent(v);
}

function query(q: Query): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) {
    if (v !== undefined && v !== null && v !== '') {
      p.set(k, String(v));
    }
  }
  const s = p.toString();
  return s ? '?' + s : '';
}
