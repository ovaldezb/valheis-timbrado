import { SignedHttp } from '../app/core/api/signed-http';
import {
  TIPOS,
  type Conteo,
  type Emisor,
  type Permiso,
  type Renglon,
  type Reporte,
  type Tenant,
  type Token,
  type Usuario,
} from '../app/core/api/models';
import { leerCer } from '../app/shared/certificado';
import { vigencia } from '../app/shared/vigencia';
import { eventos, resumen, tendencia } from './datos';

/** La API de administración, en memoria y con datos inventados. Al recargar vuelve a empezar. */

const DIA = 86_400_000;
const DEL_CLIENTE: Permiso[] = [
  'perfil.ver',
  'operacion.ver',
  'reportes.ver',
  'facturacion.ver',
  'tenant.ver',
  'token.administrar',
  'emisor.ver',
  'csd.cargar',
];
const DE_TODO: Permiso[] = [
  ...DEL_CLIENTE,
  'facturacion.cerrar',
  'tenant.listar',
  'tenant.editar',
  'tarifa.administrar',
  'emisor.editar',
  'csd.desactivar',
  'saldo.ver',
  'auditoria.ver',
  'usuario.administrar',
];

class Rechazo extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
  }
}

const iso = (t: number) => new Date(t).toISOString();

function certificado(n: number, dias: number) {
  const hasta = Date.now() + dias * DIA;
  return {
    numero: `3000100000050000341${n}`,
    valido_desde: iso(hasta - 1461 * DIA),
    valido_hasta: iso(hasta),
  };
}

/** RFC de prueba publicados por el SAT. */
function emisor(rfc: string, nombre: string, resto: Partial<Emisor>): Emisor {
  return conCompletitud({
    rfc,
    nombre,
    persona: 'moral',
    regimen_fiscal: '601',
    codigo_postal: '42501',
    series: { ingreso: 'F', ingreso_carta_porte: 'CP', pago: 'P' },
    active: true,
    version: 1,
    completitud: {},
    certificados: [],
    ...resto,
  });
}

function conCompletitud(e: Emisor): Emisor {
  const csd = vigencia(e.certificados, Date.now()).estado;
  const completitud = Object.fromEntries(
    TIPOS.map(({ clave }) => {
      const motivos = [
        ...(e.series[clave] ? [] : ['sin_serie']),
        ...(csd === 'sin' ? ['sin_csd'] : csd === 'vencido' ? ['csd_vencido'] : []),
        ...(clave === 'nomina' && !e.registro_patronal ? ['sin_registro_patronal'] : []),
      ];
      return [clave, { completo: motivos.length === 0, motivos }];
    }),
  );
  return { ...e, completitud, advertencias: csd === 'por_vencer' ? ['csd_por_vencer'] : [] };
}

function tenant(id: string, name: string, emisores: string[]): Tenant {
  return { id, name, emisores, active: true, version: 1 };
}

export class DemoHttp extends SignedHttp {
  private readonly emisores = new Map<string, Emisor>(
    [
      emisor('EKU9003173C9', 'ESCUELA KEMPER URGATE', { certificados: [certificado(1, 19)] }),
      emisor('IIA040805DZ4', 'INDISTRIA ILUMINADORA DE ALMACENES', {
        certificados: [certificado(2, 830)],
      }),
      emisor('KIJ0906199R1', 'KERNEL INDUSTIA JUGUETERA', { certificados: [certificado(3, 1310)] }),
    ].map((e) => [e.rfc, e]),
  );
  private readonly tenants = new Map<string, Tenant>(
    [
      tenant('transportes-demo', 'Transportes Demo', ['EKU9003173C9', 'KIJ0906199R1']),
      tenant('comercio-demo', 'Comercio Demo', ['IIA040805DZ4']),
    ].map((t) => [t.id, t]),
  );
  private readonly tokens = new Map<string, Token[]>([
    ['transportes-demo', [{ last4: 'x9Qa', active: true, created_at: iso(Date.now() - 40 * DIA) }]],
  ]);
  private readonly folios = new Map<string, number>();
  private readonly usuarios: Usuario[] = [
    persona('yo', 'demo@localhost', 'Persona Demo', { rol: 'super_admin' }),
    persona('u2', 'cliente@example.com', 'Cliente Demo', {
      rol: 'admin',
      tenant_id: 'transportes-demo',
    }),
    persona('u3', 'baja@example.com', 'Baja Demo', {
      rol: 'admin',
      tenant_id: 'comercio-demo',
      active: false,
    }),
  ];

  /** `cliente`: responde como al administrador de Transportes Demo. */
  constructor(private readonly cliente: boolean) {
    super();
  }

  async fetch(url: string, init: RequestInit): Promise<Response> {
    await new Promise((r) => setTimeout(r, url.endsWith('/csd') && init.body ? 1400 : 350));
    const u = new URL(url);
    const partes = u.pathname
      .replace(/^.*\/v1\/admin\//, '')
      .split('/')
      .map(decodeURIComponent);
    const cuerpo = init.body ? JSON.parse(String(init.body)) : {};
    try {
      const r = this.atender(init.method ?? 'GET', partes, u.searchParams, cuerpo);
      return r === undefined ? new Response(null, { status: 204 }) : json(200, r);
    } catch (e) {
      const x = e instanceof Rechazo ? e : new Rechazo(500, 'demo', String(e));
      return json(x.status, { error: { type: 'validation', code: x.code, message: x.message } });
    }
  }

  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- cuerpos JSON de una demo
  private atender(m: string, p: string[], q: URLSearchParams, b: any): unknown {
    const [raiz, id, sub, sub2] = p;
    const ahora = Date.now();
    const [from, to] = [Date.parse(q.get('from') ?? ''), Date.parse(q.get('to') ?? '')];
    // Un filtro deja pasar parte de los datos
    const parte = (this.cliente || q.get('tenant') ? 0.6 : 1) * (q.get('emisor') ? 0.7 : 1);
    switch (`${m} ${raiz}${id ? '/:id' : ''}${sub ? '/' + sub : ''}`) {
      case 'GET yo': {
        const t = this.tenants.get('transportes-demo')!;
        return {
          id: 'yo',
          email: 'demo@localhost',
          nombre: 'Persona Demo',
          rol: this.cliente ? 'admin' : 'super_admin',
          permisos: this.cliente ? DEL_CLIENTE : DE_TODO,
          tenant: this.cliente ? { id: t.id, nombre: t.name, emisores: t.emisores } : null,
        };
      }
      case 'GET pac/:id':
        return {
          timbres_disponibles: 8450,
          timbres_usados: 21550,
          ilimitado: false,
          consultado_at: iso(ahora),
        };
      case 'GET operacion/:id':
        if (id === 'eventos') {
          const op = q.get('operacion');
          return {
            items: eventos(ahora).filter(
              (e) =>
                (!this.cliente || e.tenant_id === 'transportes-demo') &&
                (!op || (e.operacion ?? 'timbrado') === op),
            ),
          };
        }
        if (id === 'resumen') return escalar(resumen(from, to), parte);
        return escalar(tendencia(from, to, q.get('por') === 'hora' ? 'hora' : 'dia'), parte);
      case 'GET reportes/:id':
        return this.reporte(from, to, parte, q);
      case 'GET facturacion/:id':
        return this.facturacion(id);

      case 'GET emisores':
        return {
          items: [...this.emisores.values()].filter((e) => this.alcanza(e.rfc)),
        };
      case 'POST emisores':
        if (this.emisores.has(b.rfc)) {
          throw new Rechazo(409, 'already_exists', `El emisor ${b.rfc} ya existe`);
        }
        return this.guardar(emisor(b.rfc, b.nombre, { ...b, series: b.series ?? {} }));
      case 'GET emisores/:id':
        return this.emisorDe(id);
      case 'PATCH emisores/:id': {
        const e = this.emisorDe(id);
        return this.guardar({ ...e, ...b, version: e.version + 1 });
      }
      case 'GET emisores/:id/csd':
        return { items: this.emisorDe(id).certificados ?? [] };
      case 'POST emisores/:id/csd': {
        const c = leerCer(Uint8Array.from(atob(b.cer_base64), (x) => x.charCodeAt(0)));
        if (!c) throw new Rechazo(422, 'invalid_field', 'No es un certificado del SAT');
        const cert = {
          numero: c.numero,
          valido_desde: c.desde.toISOString(),
          valido_hasta: c.hasta.toISOString(),
        };
        const e = this.emisorDe(id);
        this.guardar({ ...e, certificados: [...(e.certificados ?? []), cert] });
        return cert;
      }
      case 'GET emisores/:id/series':
        return {
          items: Object.values(this.emisorDe(id).series)
            .filter((s) => s)
            .map((serie) => ({
              serie,
              siguiente: this.folios.get(`${id}/${serie}`) ?? 1,
              asignados: 0,
            })),
        };
      case 'PUT emisores/:id/series':
        this.folios.set(`${id}/${sub2}`, b.folio);
        return { serie: sub2, siguiente: b.folio, asignados: 0 };
      case 'GET emisores/:id/plantillas':
      case 'GET tenants/:id/tarifas':
      case 'GET auditoria':
        return { items: [] };

      case 'GET tenants':
        return { items: [...this.tenants.values()] };
      case 'POST tenants':
        if (this.tenants.has(b.id)) {
          throw new Rechazo(409, 'already_exists', `El tenant ${b.id} ya existe`);
        }
        this.tenants.set(b.id, tenant(b.id, b.name, b.emisores));
        return this.tenants.get(b.id);
      case 'GET tenants/:id':
        return this.tenantDe(id);
      case 'PATCH tenants/:id': {
        const t = this.tenantDe(id);
        this.tenants.set(id, { ...t, ...b, version: t.version + 1 });
        return this.tenants.get(id);
      }
      case 'GET tenants/:id/tokens':
        return { items: this.tokens.get(id) ?? [] };
      case 'POST tenants/:id/tokens': {
        const azar = Array.from(crypto.getRandomValues(new Uint8Array(36)), (x) =>
          'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789'.charAt(x % 57),
        ).join('');
        const t = { last4: azar.slice(-4), active: true, created_at: iso(ahora) };
        this.tokens.set(id, [t, ...(this.tokens.get(id) ?? [])]);
        return { ...t, token: `demo_${azar}` };
      }
      case 'DELETE tenants/:id/tokens':
        this.tokens.set(
          id,
          (this.tokens.get(id) ?? []).map((t) =>
            t.last4 === sub2 ? { ...t, active: false, revoked_at: iso(ahora) } : t,
          ),
        );
        return undefined;

      case 'GET usuarios':
        return { items: this.usuarios };
      case 'POST usuarios': {
        const u = persona(`u${this.usuarios.length + 1}`, b.email, b.nombre, b);
        this.usuarios.push(u);
        return { ...u, invitado: true };
      }
      case 'PATCH usuarios/:id': {
        const i = this.usuarios.findIndex((u) => u.id === id);
        this.usuarios[i] = { ...this.usuarios[i], ...b, version: this.usuarios[i].version + 1 };
        return this.usuarios[i];
      }
      case 'POST usuarios/:id/invitacion':
        return undefined;
    }
    throw new Rechazo(m === 'GET' ? 404 : 403, 'demo', 'La demo no simula esta acción.');
  }

  private alcanza(rfc: string): boolean {
    return !this.cliente || this.tenantDe('transportes-demo').emisores.includes(rfc);
  }
  private emisorDe(rfc: string): Emisor {
    const e = this.emisores.get(rfc);
    if (!e || !this.alcanza(rfc)) throw new Rechazo(404, 'not_found', 'El emisor no existe');
    return e;
  }
  private tenantDe(id: string): Tenant {
    const t = this.tenants.get(id);
    if (!t) throw new Rechazo(404, 'not_found', 'El tenant no existe');
    return t;
  }
  private guardar(e: Emisor): Emisor {
    const x = conCompletitud(e);
    this.emisores.set(x.rfc, x);
    return x;
  }

  private reporte(from: number, to: number, parte: number, q: URLSearchParams): Reporte {
    const antes = from - (to - from);
    const de = (a: number, b: number): Conteo => {
      const r = resumen(a, b);
      return escalar(
        { solicitudes: r.solicitudes, timbrados: r.timbrados, fallos: r.fallos },
        parte,
      );
    };
    const actual = de(from, to);
    // La demo calcula cada periodo con su propio "ahora": el anterior se baja para que se note
    const anterior = escalar(de(antes, from), 0.84);
    const repartir = (claves: readonly (readonly [string, number, number])[]): Renglon[] =>
      claves.map(([clave, a, b]) => ({
        clave,
        actual: escalar(actual, a),
        anterior: escalar(anterior, b),
      }));
    const uno = q.get('emisor');
    const rfcs = [...this.emisores.keys()].filter((r) => this.alcanza(r));
    return {
      desde: iso(from),
      hasta: iso(to),
      anterior_desde: iso(antes),
      actual,
      anterior,
      por_tenant: repartir([
        ['transportes-demo', 0.64, 0.55],
        ['comercio-demo', 0.36, 0.45],
      ]),
      por_emisor: repartir(
        uno
          ? [[uno, 1, 1]]
          : rfcs.length === 2
            ? [
                [rfcs[0], 0.7, 0.6],
                [rfcs[1], 0.3, 0.4],
              ]
            : rfcs.slice(0, 3).map((r, i) => [r, [0.45, 0.36, 0.19][i], [0.4, 0.45, 0.15][i]]),
      ),
      por_tipo: repartir([
        ['ingreso', 0.58, 0.6],
        ['ingreso_carta_porte', 0.27, 0.2],
        ['pago', 0.12, 0.15],
        ['egreso', 0.03, 0.05],
      ]),
      errores: escalar(resumen(from, to).errores, parte),
    };
  }

  private facturacion(periodo: string) {
    const cuenta = (t: Tenant, timbres: number) => ({
      tenant_id: t.id,
      nombre: t.name,
      timbres,
      tarifa: { vigente_desde: '2026-10', precio_unitario: '1.200000', iva_tasa: '0.160000' },
      subtotal: (timbres * 1.2).toFixed(2),
      iva: (timbres * 1.2 * 0.16).toFixed(2),
      total: (timbres * 1.2 * 1.16).toFixed(2),
      avisos: [],
      desglose: t.emisores.map((e) => ({
        emisor: e,
        tipo: 'ingreso',
        cantidad: Math.round(timbres / t.emisores.length),
      })),
    });
    const cuentas = [...this.tenants.values()]
      .filter((t) => !this.cliente || t.id === 'transportes-demo')
      .map((t, i) => cuenta(t, [2610, 1480][i] ?? 0));
    const suma = (f: 'subtotal' | 'iva' | 'total') =>
      cuentas.reduce((a, c) => a + Number(c[f]), 0).toFixed(2);
    return {
      periodo,
      desde: iso(Date.now()),
      hasta: iso(Date.now()),
      moneda: 'MXN',
      tenants: cuentas,
      totales: {
        timbres: cuentas.reduce((a, c) => a + c.timbres, 0),
        subtotal: suma('subtotal'),
        iva: suma('iva'),
        total: suma('total'),
      },
      cierre: null,
      diferencias: [],
      calculado_at: iso(Date.now()),
    };
  }
}

function persona(id: string, email: string, nombre: string, resto: Partial<Usuario>): Usuario {
  return {
    id,
    email,
    nombre,
    rol: 'admin',
    active: true,
    version: 1,
    created_at: iso(Date.now()),
    ...resto,
  };
}

/** Multiplica los conteos, sin tocar latencias ni fechas. */
function escalar<T>(x: T, k: number): T {
  const CONTEOS = new Set([
    'solicitudes',
    'timbrados',
    'fallos',
    'cantidad',
    'solicitadas',
    'canceladas',
    'rechazadas',
    'pendientes',
  ]);
  if (Array.isArray(x)) return x.map((v) => escalar(v, k)) as T;
  if (x === null || typeof x !== 'object') return x;
  return Object.fromEntries(
    Object.entries(x).map(([c, v]) => [
      c,
      CONTEOS.has(c) && typeof v === 'number' ? Math.round(v * k) : escalar(v, k),
    ]),
  ) as T;
}

function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}
