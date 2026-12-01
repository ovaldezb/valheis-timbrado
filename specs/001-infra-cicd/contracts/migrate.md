# Contrato: Función `migrate`

**Función**: `valheis-timbrado-<stage>-migrate`
- Corre fuera de VPC (conexión directa a Atlas), con el rol `valheis-timbrado-<stage>-lambda`.
- No tiene evento HTTP; solo se invoca directamente.
- Solo la pueden invocar el rol `valheis-timbrado-gha-deploy-<stage>` y los operadores.

## Invocación (desde el pipeline, después de `serverless deploy`)

```bash
serverless invoke --stage <stage> --function migrate
```

No recibe datos de entrada; el evento se ignora.

## Comportamiento

1. Si no existe `/valheis-timbrado/<stage>/mongodb/uri`, responde `status: "skipped"` (infraestructura
   desplegada antes que Atlas). La invocación **no** falla el pipeline y se muestra como advertencia;
   las pruebas de humo sí fallarán, porque la API no autoriza sin base de datos.
2. Aplica cada índice de `indexes.py` con `create_index` (idempotente).
   - Si un índice existente difiere en sus opciones, responde `status: "error"` sin borrar nada.
     Cambiar un índice requiere una migración explícita.
3. Responde.

## Salida

```json
{
  "status": "ok",
  "environment": "pruebas",
  "database": "valheis_timbrado_pruebas",
  "indexes_applied": ["api_keys_api_key_id_unique", "api_keys_tenant"]
}
```

`status` ∈ `ok` | `skipped` | `error`. Si es `error`, incluye además
`error: { code, message }`. El pipeline falla si `status == "error"` o si la invocación lanza una
excepción.

## Garantías

- Es idempotente: invocarla N veces deja el mismo estado.
- Nunca borra índices ni documentos.
- Timeout de 60 s.
