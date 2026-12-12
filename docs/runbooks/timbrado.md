# Runbook: operación del timbrado

La función `valheis-timbrado-<stage>-cfdi` atiende las rutas de la spec 002. Decisiones de fondo en
[decisiones.md](../decisiones.md) (D-019 a D-022).

## Alarmas

| Alarma | Qué significa | Qué hacer |
|---|---|---|
| `cfdi-errors` | La Lambda falló sin responder (pánico o timeout de 29 s) | Revisar el log de la invocación; el cliente recibió 5xx y puede reintentar con la misma llave |
| `cfdi-incidents` | `bitacora_write_failed` o `state_write_failed` | Ver abajo |
| `cfdi-pending` | 5 o más `pac_pending` en 5 minutos | SW no confirma timbrados: revisar el estado de SW y el saldo (`vt GET /v1/admin/pac/saldo`) |
| `api-5xx` | API Gateway devolvió 5xx | Correlacionar con las alarmas anteriores |

## Incidentes

**`bitacora_write_failed`**: el registro de bitácora no se escribió tras tres intentos. El log trae
el registro completo en `registro` (sin comprobante ni secretos). Insertarlo a mano en la colección
`bitacora` desde Atlas con el usuario `-admin` ([atlas.md](./atlas.md)) para que la bitácora y el uso
queden completos (SC-009).

**`state_write_failed`**: no se guardó el estado de una solicitud (`customid` en el log). El
resultado ya se le informó al cliente; si el cliente reintenta con la misma llave, el servicio lo
resuelve solo (SW responde CFDI3307 y se recupera el CFDI). No hay que corregir nada a mano salvo que
la solicitud siga en `procesando` o `pendiente` y el cliente no reintente: en ese caso basta con que
el cliente consulte o reintente con su llave.

## Pendientes

Una solicitud queda `pendiente` (HTTP 202) cuando SW no confirmó el timbrado después de un reintento.
El folio y el XML ya están fijos. El cliente debe **reintentar con la misma llave**: el servicio
reenvía el mismo XML con el mismo `customid`; si SW ya lo había timbrado, responde CFDI3307 y se
recupera el XML (`pendiente_resuelto` en la bitácora). No hay proceso en segundo plano (D-022).

Para revisar pendientes viejos:

```js
db.solicitudes.find({estado: "pendiente", updated_at: {$lt: new Date(Date.now() - 3600e3)}},
  {tenant_id: 1, rfc: 1, llave: 1, serie: 1, folio: 1, uuid: 1})
```

Si el cliente no va a reintentar, se le pide que lo haga o que consulte por llave; nunca se timbra de
nuevo con otro `customid`, porque eso podría duplicar el CFDI.

## Cancelaciones (spec 009)

La función `valheis-timbrado-<stage>-seguimiento` revisa cada 15 minutos las cancelaciones
`en_proceso` y `pendiente` (D-029). Estados y qué hacer:

| Estado | Qué significa | Qué hacer |
|---|---|---|
| `en_proceso` | El SAT recibió la solicitud (201) y espera al receptor | Nada; el seguimiento la cierra |
| `pendiente` con `pac_pending` | SW no respondió | Nada; el seguimiento consulta al SAT y, si hace falta, la reenvía. Si hay muchas, revisar SW |
| `pendiente` con `sat_sin_registro` | El SAT aún no registra el CFDI (205) | Nada; se reintenta cada 6 h |
| `rechazada` con `csd_cancelacion` | El SAT rechazó el usuario o el certificado (3xx) | Revisar el CSD del emisor en SW ([sw.md](./sw.md)) |

| Alarma | Qué significa | Qué hacer |
|---|---|---|
| `seguimiento-errors` | El seguimiento falló 3 veces seguidas (45 min) | Revisar su log: casi siempre Atlas |
| `cancelacion-incidents` | `cancelacion_sin_confirmar` (más de 7 días sin respuesta del SAT), `state_write_failed` o `bitacora_write_failed` | Ver abajo |

**`cancelacion_sin_confirmar`**: consultar el CFDI en el portal del SAT. Si está cancelado, el
seguimiento lo verá en su siguiente consulta; si sigue vigente sin solicitud, avisar al cliente.

```js
db.cancelaciones.find({estado: {$in: ["pendiente", "en_proceso"]}, created_at: {$lt: new Date(Date.now() - 7*864e5)}},
  {tenant_id: 1, rfc: 1, uuid: 1, llave: 1, estado: 1, codigo_sat: 1, estatus_sat: 1, consultas: 1})
```

**Un cliente recibe `404` al cancelar un CFDI que sí puede consultar**: lo timbró otro tenant con el
mismo emisor (log `cancelacion_otro_tenant`). Cancelar es irreversible, así que solo lo hace el tenant
que timbró (D-029). Lo pide ese tenant.

**Dónde está el acuse**: en `cancelaciones.acuse` y en `comprobantes.cancelacion.acuse` (D-031).

## Folios

Los folios se asignan una sola vez por solicitud y nunca se reutilizan. Un folio puede quedar sin
CFDI si la Lambda falla justo después de asignarlo (se ve como un hueco en la serie); es normal y no
tiene efecto fiscal. Para empezar una serie en otro número: `vt PUT
/v1/admin/emisores/<rfc>/series/<serie>/folio-inicial` antes del primer timbrado.

## Archivos

El XML timbrado se guarda con el comprobante en MongoDB (`comprobantes.xml`) y se entrega en la
respuesta y en las consultas (D-031); el acuse de cancelación, igual. No se generan PDF ni se escriben archivos en S3. El bucket
`valheis-timbrado-<stage>-cfdi-<cuenta>` se conserva con su Object Lock: bajo `cfdi/` quedan los
archivos de los comprobantes timbrados en pruebas antes de la spec 011 (sin migrar), y bajo
`catalogos/` los archivos del SAT.
