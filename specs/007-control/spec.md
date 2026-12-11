# Spec 007: control de operación, fallos y facturación

**Estado**: implementada. **Rama**: `007-control`. **Depende de**: spec 002 (bitácora), spec 003
(administración), spec 006 (consola). **Decisión**: D-027.

## Problema

La plataforma timbra para varios clientes con una sola cuenta del PAC. Hace falta saber, en todo
momento y sin ir a los logs:

- **quién** hizo cada solicitud: tenant y qué token;
- **dónde** y **cómo**: IP, cliente HTTP y duración;
- **qué pasó** y **por qué**, con un responsable claro: cliente, configuración, PAC o plataforma;
- **cuánto se le cobra** a cada cliente cada mes, con un estado de cuenta que no cambie después de
  cerrado;
- si lo que cobramos cuadra con lo que el PAC nos descontó;
- **y enterarse antes que el cliente** cuando algo falla.

Antes de esta spec, la bitácora ya guardaba cada timbrado y cada rechazo. Pero las caídas de la
plataforma (base de datos, catálogos, almacenamiento) no quedaban registradas, no se sabía qué
token se usó y no había tarifas ni estados de cuenta.

## Historias

1. **Como operador**, veo en un tablero los totales del periodo:
   - solicitudes, timbrados y fallos por responsable;
   - los errores más frecuentes, con su código, su mensaje y cuándo pasaron por última vez;
   - el uso por tenant;
   - la latencia del PAC (p50 y p95).
2. **Como operador**, busco solicitudes de todos los tenants por tenant, emisor, evento,
   responsable, código de error, UUID, id de correlación y fechas. Veo la traza completa de cada
   una: token, IP, cliente HTTP, duración, latencia del PAC, error y campos rechazados.
3. **Como operador**, fijo la tarifa de cada tenant: precio por timbre y tasa de IVA, vigente a
   partir de un mes. Los cambios no alteran los meses anteriores.
4. **Como operador**, consulto el estado de cuenta de un mes: timbres facturables por tenant, por
   emisor y por tipo, con subtotal, IVA y total. Descargo el detalle en CSV (un renglón por
   timbre) para que el cliente concilie.
5. **Como operador**, cierro un mes vencido. El cierre guarda el estado de cuenta tal como está,
   con su huella SHA-256. Si después cambia algo (por ejemplo, un pendiente que se resolvió
   tarde), el estado de cuenta lo muestra como diferencia, en lugar de cambiar en silencio.
6. **Como operador**, veo la conciliación del mes: timbres que facturamos contra timbres que
   descontó SW, según las lecturas de saldo que se guardan cada hora.
7. **Como responsable de la plataforma**, recibo una alarma cuando:
   - falla la plataforma;
   - el PAC falla o se vuelve lento;
   - el saldo de timbres baja del umbral.

## Requisitos

- **FR-001** Todo intento de timbrado queda en la bitácora, también los que fallan por la
  plataforma (`falla_plataforma`) o por una solicitud en curso (`en_proceso`).
- **FR-002** Cada evento guarda:
  - `token_last4`;
  - `origen.ip` y `origen.user_agent` (truncado a 256 caracteres);
  - `duracion_ms`: desde que se recibió la solicitud hasta el registro;
  - `responsable`, en los fallos.

  Nunca guarda el token, sus datos de nómina ni el cuerpo de la solicitud.
- **FR-003** Clasificación del responsable, en una función pura con pruebas:
  - `cliente`: datos inválidos, conflicto de idempotencia, solicitud en curso o rechazo del
    SAT/SW por el contenido;
  - `configuracion`: el emisor no está listo o no está autorizado para el token, o las
    credenciales del PAC no sirven;
  - `pac`: el PAC no responde o no confirmó el timbrado;
  - `plataforma`: falla de nuestra infraestructura.
- **FR-004** Métricas EMF por solicitud (`ValheisTimbrado`, dimensión `Stage`): `Solicitudes`,
  `Timbrados`, `Fallos` y `LatenciaPAC`, y `Fallos` también por `Responsable`.
- **FR-005** Alarmas:
  - fallos de la plataforma (3 o más en 5 min);
  - fallos del PAC (5 o más en 5 min);
  - latencia p95 del PAC mayor a 8 s durante 15 min;
  - saldo de timbres por debajo del umbral del stage.

  Además, un tablero de CloudWatch con todo esto.
- **FR-006** El **timbre facturable** es un evento `timbrado` o `pendiente_resuelto` con estatus
  `exito`. Se fecha por `timbrada_at`, en la hora de la Ciudad de México. Los reintentos
  idempotentes, los rechazos y los pendientes no se facturan.
- **FR-007** Tarifas por tenant, versionadas por mes (`vigente_desde = AAAA-MM`):
  - precio por timbre en MXN, con hasta 6 decimales y mayor que 0;
  - tasa de IVA, por omisión `0.160000`.

  El mes M usa la tarifa más reciente con `vigente_desde ≤ M`. Un tenant sin tarifa aparece en el
  estado de cuenta con la cantidad de timbres, el aviso `sin_tarifa` y montos en cero.
- **FR-008** Montos con el decimal propio (D-002), nunca con flotantes:
  - subtotal = cantidad × precio, redondeado a 2 decimales;
  - IVA = subtotal × tasa, redondeado a 2 decimales;
  - total = subtotal + IVA.
- **FR-009** Cierre del mes:
  - solo de meses ya vencidos;
  - una sola vez;
  - guarda el estado de cuenta completo y su SHA-256, con el actor que lo cerró;
  - queda en la auditoría.

  Un mes cerrado devuelve lo guardado, más `diferencias` si el cálculo de hoy no coincide.
- **FR-010** Saldo del PAC leído cada hora por la función `vigia`. Cada lectura guarda
  disponibles, usados e ilimitado, y emite la métrica `TimbresDisponibles`. La conciliación del
  mes compara los `usados` de la primera y la última lectura del mes contra los timbres
  facturables.
- **FR-011** Endpoints de administración (contrato en `specs/003-admin-api/contracts`):
  - `GET /v1/admin/operacion/resumen`
  - `GET /v1/admin/operacion/eventos`
  - `GET|PUT /v1/admin/tenants/{id}/tarifas`
  - `GET /v1/admin/facturacion/{periodo}`
  - `GET /v1/admin/facturacion/{periodo}/tenants/{id}/detalle` (CSV)
  - `POST /v1/admin/facturacion/{periodo}/cierre`
- **FR-012** La consola agrega las pantallas **Operación** y **Facturación**, y la sección de
  tarifas en el detalle del tenant.
- **FR-013** Pruebas unitarias de toda la lógica (clasificación, montos, periodos, cierre y
  conciliación), de integración contra mongo:8 para las agregaciones, y de componentes de las
  pantallas.

## Fuera de alcance

- **Emitir la factura (CFDI) al tenant.** El estado de cuenta es la base, y se puede timbrar con
  la misma plataforma más adelante.
- **Cortar el servicio a un tenant por cuota.** Bloquear el timbrado de un cliente es una decisión
  de negocio. Aquí se mide y se alerta; si se decide limitar, se agrega con su propia spec.
- **Cancelaciones.** La plataforma todavía no cancela.

## Criterios de éxito

- **SC-001** Ante cualquier fallo reportado por un cliente, el operador encuentra la solicitud con
  el id de correlación y sabe el responsable y el motivo en menos de 1 minuto.
- **SC-002** El estado de cuenta de un mes cerrado no cambia, aunque cambien las tarifas.
- **SC-003** Una caída de la plataforma o del PAC dispara una alarma en 5 min o menos.
