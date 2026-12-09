# Runbook: control de operación, fallos y facturación

Spec 007. Por qué está hecho así: [D-027](../decisiones.md). En la consola, las pantallas
**Operación** y **Facturación**, más la sección **Tarifa por timbre** en el detalle de cada tenant.
Con la CLI, las mismas rutas en `/v1/admin/operacion/*` y `/v1/admin/facturacion/*`.

## Un cliente reporta un fallo

1. Pídele el `X-Correlation-Id` de la respuesta (también viene en el cuerpo del error).
2. En **Operación → Bitácora de timbrado**, pégalo en *Id de la solicitud*. Si el cliente da su
   ticket o su llave, usa *Referencia del cliente* o *Idempotency-Key* (spec 008). Si no tiene
   ninguno, filtra por tenant, RFC emisor y fechas.
3. Abre el evento. Ahí ves quién (tenant y token `…last4`), desde dónde (IP y cliente HTTP), cuánto
   tardó, la latencia del PAC y el motivo.
4. El responsable dice quién actúa:

| Responsable | Qué es | Qué hacer |
|---|---|---|
| Cliente | Datos inválidos, rechazo del SAT/SW, llave idempotente con otro cuerpo, solicitud en curso | Compartir el motivo y los campos con el integrador; no hay nada que corregir de nuestro lado |
| Configuración | Emisor incompleto, emisor no autorizado para el token, credenciales del PAC inválidas | Completar el emisor (CSD, series, régimen), revisar los emisores del tenant o el secreto de SW ([sw.md](./sw.md)) |
| PAC | SW no responde o no confirmó el timbrado (`pac_pending`) | Revisar el estado de SW; los pendientes se resuelven solos al reintentar con la misma llave ([timbrado.md](./timbrado.md)) |
| Plataforma | Base de datos, catálogos o almacenamiento no disponibles | Revisar Atlas, la carga de catálogos y S3; correlacionar con las alarmas |

## Alarmas

| Alarma | Umbral | Qué hacer |
|---|---|---|
| `fallos-plataforma` | 3 o más en 5 min | En Operación, filtra responsable *Plataforma* y mira el código: `storage_unavailable` (S3), `catalog_unavailable` (catálogos, [catalogos.md](./catalogos.md)), errores de Mongo ([atlas.md](./atlas.md)) |
| `fallos-pac` | 5 o más en 5 min | Estado de SW; si hay muchos `pac_pending`, avisar a los clientes que reintenten con la misma llave |
| `latencia-pac` | p95 > 8 s durante 15 min | SW está lento. API Gateway corta a los 29 s: si sigue subiendo, habrá pendientes |
| `saldo-bajo` | Menos de `saldoMinimo` timbres (100 en pruebas, 1 000 en producción) | Comprar timbres en SW. El umbral se cambia en `serverless.yml` (`params`) |
| `seguimiento-errors` / `cancelacion-incidents` | Spec 009 | Ver [timbrado.md](./timbrado.md#cancelaciones-spec-009) |
| `vigia-errors` | El vigía falló 3 horas seguidas | El saldo no se está leyendo: revisar el log de `valheis-timbrado-<stage>-vigia` (SW o Atlas). La conciliación de esas horas queda sin lecturas |

El tablero de CloudWatch `valheis-timbrado-<stage>-operacion` (output `OperacionDashboardUrl`)
junta todo esto.

## Tarifas

- En el detalle del tenant, **Tarifa por timbre**: mes desde el que aplica, precio en MXN (hasta 6
  decimales) y tasa de IVA (por omisión 0.16).
- Una tarifa aplica desde su mes hasta que otra la reemplace. Guardar otra en el mismo mes la
  reemplaza. Todo queda en la auditoría (`tarifa.set`).
- No se puede fijar una tarifa en un mes cerrado.
- Un tenant sin tarifa aparece en el estado de cuenta con su cantidad de timbres, montos en cero y
  el aviso **Sin tarifa**.

## Cierre del mes

1. A partir del día 1, en **Facturación**, elige el mes anterior.
2. Revisa los avisos **Sin tarifa** y la conciliación. Si la diferencia contra SW no es 0, revisa
   antes de cerrar (pendientes sin resolver o timbrado por fuera de la plataforma).
3. Descarga el CSV de cada tenant que lo pida: un renglón por timbre, con UUID, emisor, receptor,
   serie, folio, total, token e id de correlación.
4. **Cerrar el mes** y confirmar. Queda la huella SHA-256 y quién lo cerró, y se registra en la
   auditoría (`facturacion.cierre`). **No se puede deshacer.**
5. Si después aparece el aviso *El cálculo de hoy no coincide con lo cerrado*, algo cambió en la
   bitácora de ese mes (por ejemplo, un pendiente resuelto tarde). Lo cobrado sigue siendo lo
   cerrado. La diferencia se ajusta a mano en el siguiente cobro.

## Problemas

| Síntoma | Causa | Qué hacer |
|---|---|---|
| CSV: *El detalle excede 25000 timbres* | Límite de 6 MB de respuesta de Lambda | Exportar desde Atlas con el usuario `-admin`, filtrando por tenant y `timbrada_at` del mes |
| Conciliación: *Sin lecturas de saldo suficientes* | El vigía no corrió en el mes (recién desplegado o con fallas) | Normal el primer mes. Si no, revisar `vigia-errors` |
| Conciliación: *cuenta ilimitada* | El plan de SW no descuenta timbres | Nada que conciliar |
| El cliente dice que un ticket salió dos veces | Mandó el ticket con llaves distintas y sin `X-Referencia` | Busca por el ticket o por el RFC receptor y las fechas. Comparte con el integrador la [guía](../integradores.md): llave derivada del ticket y `X-Referencia` |
| Un cliente recibe `409 referencia_duplicada` | Ese ticket ya tiene un documento del mismo tipo, activo | El mensaje trae el UUID original. Si el original está pendiente, se resuelve reintentando con **su** llave (viene en `detail`) |
| Latencia del PAC en 0 ms en el tablero | No hubo llamadas al PAC en el periodo | Normal en periodos sin timbrado |
