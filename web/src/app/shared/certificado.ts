/**
 * Lee lo público de un .cer del SAT en el navegador (spec 013): de quién es y hasta cuándo sirve. Con
 * eso se avisa de un archivo equivocado antes de enviar la llave. No valida la firma: quien decide es
 * la API (internal/sat/csd.go).
 */
export interface DatosCer {
  readonly rfc: string;
  readonly nombre: string;
  readonly numero: string;
  readonly desde: Date;
  readonly hasta: Date;
  /** Es una e.firma, que no sirve para timbrar. */
  readonly esFiel: boolean;
}

interface Nodo {
  readonly tag: number;
  readonly valor: Uint8Array;
}

// OID en DER
const RFC_OID = '55042d'; // 2.5.4.45, x500UniqueIdentifier
const NOMBRE_OID = '550403'; // 2.5.4.3, commonName
const USO_OID = '551d0f'; // 2.5.29.15, keyUsage
const CIFRA_O_ACUERDA = 0x10 | 0x08;

/** null si no es un certificado del SAT legible. */
export function leerCer(bytes: Uint8Array): DatosCer | null {
  try {
    const [cert] = nodos(bytes);
    const tbs = nodos(nodos(cert.valor)[0].valor);
    // [0] version es opcional
    const i = tbs[0].tag === 0xa0 ? 1 : 0;
    const numero = texto(tbs[i].valor);
    const [desde, hasta] = nodos(tbs[i + 3].valor).map(fecha);
    const sujeto = new Map(
      nodos(tbs[i + 4].valor).flatMap((conjunto) =>
        nodos(conjunto.valor).map((par) => {
          const [oid, v] = nodos(par.valor);
          return [hex(oid.valor), texto(v.valor)] as const;
        }),
      ),
    );
    const rfc = (sujeto.get(RFC_OID) ?? '').split('/')[0].trim().toUpperCase();
    if (!/^\d{20}$/.test(numero) || !rfc || isNaN(+desde) || isNaN(+hasta)) return null;
    return {
      rfc,
      numero,
      desde,
      hasta,
      nombre: sujeto.get(NOMBRE_OID) ?? '',
      esFiel: (uso(tbs) & CIFRA_O_ACUERDA) !== 0,
    };
  } catch {
    return null;
  }
}

/** Primer byte de keyUsage; 0 si no viene. */
function uso(tbs: readonly Nodo[]): number {
  const ext = tbs.find((n) => n.tag === 0xa3);
  if (!ext) return 0;
  for (const e of nodos(nodos(ext.valor)[0].valor)) {
    const partes = nodos(e.valor);
    if (hex(partes[0].valor) === USO_OID) {
      // OCTET STRING que envuelve un BIT STRING: bits sin usar y luego los bits
      return nodos(partes[partes.length - 1].valor)[0].valor[1] ?? 0;
    }
  }
  return 0;
}

/** Los elementos DER seguidos que hay en `b`. */
function nodos(b: Uint8Array): Nodo[] {
  const out: Nodo[] = [];
  for (let i = 0; i < b.length;) {
    const tag = b[i++];
    let largo = b[i++];
    if (largo & 0x80) {
      let n = largo & 0x7f;
      if (n === 0 || n > 3) throw new Error('longitud DER no válida');
      for (largo = 0; n > 0; n--) largo = largo * 256 + b[i++];
    }
    if (!(i + largo <= b.length)) throw new Error('DER incompleto');
    out.push({ tag, valor: b.subarray(i, i + largo) });
    i += largo;
  }
  return out;
}

const UTF8 = new TextDecoder();
const texto = (b: Uint8Array) => UTF8.decode(b);
const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');

/** UTCTime (AAMMDDhhmmssZ) o GeneralizedTime (AAAAMMDDhhmmssZ). */
function fecha(n: Nodo): Date {
  const t = texto(n.valor);
  const largo = n.tag === 0x18 ? t : (Number(t.slice(0, 2)) < 50 ? '20' : '19') + t;
  const m = /^(\d{4})(\d\d)(\d\d)(\d\d)(\d\d)(\d\d)Z$/.exec(largo);
  return new Date(m ? `${m[1]}-${m[2]}-${m[3]}T${m[4]}:${m[5]}:${m[6]}Z` : NaN);
}
