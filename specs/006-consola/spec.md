# Spec 006: consola web de administración

**Estado**: implementada. **Rama**: `006-consola`. **Depende de**: spec 003 (API de administración),
spec 001 (despliegue). **Decisión**: D-026.

## Problema

La administración (spec 003) solo se usa con la CLI: asumir el rol de operador con MFA y firmar cada
petición con `curl --aws-sigv4`. Funciona para quien administra AWS, pero no para quien da de alta
clientes, carga CSD o revisa la auditoría todos los días. Hace falta una consola web **sin bajar la
seguridad**: misma API, mismas barreras, MFA obligatorio y auditoría con nombre.

## Historias

1. **Como operador**, entro con correo, contraseña y un código TOTP; la primera vez cambio la
   contraseña temporal y registro el TOTP con un QR.
2. **Como operador**, doy de alta un tenant, emito su token (lo veo una sola vez y lo copio),
   lo reviso y lo revoco con confirmación.
3. **Como operador**, doy de alta un emisor, veo qué le falta para timbrar cada tipo de documento,
   cargo su CSD (.cer, .key y contraseña), fijo el folio inicial de una serie y administro sus
   plantillas de concepto.
4. **Como operador**, consulto la auditoría filtrando por recurso, acción, actor y fechas, y veo el
   antes y después de cada cambio.
5. **Como operador**, veo el saldo de timbres del PAC.
6. **Como administrador de AWS**, doy de alta y de baja a los operadores de la consola y les reinicio
   el MFA sin tocar código.

## Requisitos

- **FR-001** Usuarios en un user pool de Cognito por ambiente: solo los crea un operador
  (sin registro público), contraseña de 14+ con mayúsculas, minúsculas, números y símbolos, **TOTP
  obligatorio**, sesión de 60 min con renovación hasta 8 h, revocación de tokens al salir.
- **FR-002** El navegador obtiene credenciales temporales de un identity pool (solo identidades
  autenticadas) con el rol `valheis-timbrado-<stage>-console`, que solo puede invocar
  `/v1/admin/*`, y firma cada petición con SigV4. La API no cambia de contrato.
- **FR-003** La política de recurso de la API acepta `/v1/admin/*` solo del rol de operador y del rol
  de la consola; el preflight `OPTIONS` (sin firma) queda fuera del Deny.
- **FR-004** La Lambda de administración acepta la sesión del rol de la consola solo si viene del
  identity pool y del user pool del stack, autenticada; la auditoría registra `console/<sub>`.
- **FR-005** CORS: el preflight lo responde API Gateway; las respuestas de la Lambda y los errores de
  API Gateway (4XX/5XX) llevan el origen exacto de la consola.
- **FR-006** Sitio estático en un bucket privado detrás de CloudFront (OAC), con CSP estricta
  (`script-src 'self'`, `connect-src` solo a la API del stage y a Cognito de la región,
  `frame-ancestors 'none'`), HSTS, `X-Frame-Options: DENY` y `Referrer-Policy: no-referrer`.
- **FR-007** El mismo build sirve para los dos ambientes: `config.json` sale de los outputs del stack
  en cada despliegue y la app lo valida al arrancar.
- **FR-008** Los secretos no se guardan en el navegador más allá de lo indispensable: tokens de
  Cognito en `sessionStorage` (se van al cerrar la pestaña), el token de un tenant solo en memoria
  hasta que el operador lo descarta, la contraseña del CSD se limpia del formulario tras enviarse
  (con éxito o con error) y el QR del TOTP se genera en el navegador.
- **FR-009** Accesibilidad WCAG AA: etiquetas, foco visible, `role=alert` en errores, sin diálogos
  del navegador (las confirmaciones son en línea), lint de accesibilidad de templates en CI.
- **FR-010** Errores de la API mostrados con su mensaje, los campos rechazados y el id de
  correlación; una sesión vencida lleva a iniciar sesión.
- **FR-011** Pruebas unitarias y de componentes con cobertura ≥ 80 % en CI; pruebas de humo del
  sitio desplegado.

## Fuera de alcance

- Dominio propio y certificado (se usa el de CloudFront; se puede agregar después).
- Roles distintos dentro de la consola (lectura vs. escritura): todos los operadores pueden todo,
  como con la CLI. Si se necesita, se agrega un segundo rol y grupos de Cognito.
- Timbrar desde la consola: el timbrado es de los sistemas de los clientes (API con token).

## Criterios de éxito

- **SC-001** Un operador nuevo entra por primera vez (contraseña + alta de TOTP) en menos de 3 min.
- **SC-002** Alta de tenant + emisión de token en menos de 1 min.
- **SC-003** Sin MFA o sin usuario del pool, ninguna petición a `/v1/admin/*` pasa (403).
