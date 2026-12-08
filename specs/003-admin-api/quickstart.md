# Quickstart: API de Administración

Valida la spec 003 en el ambiente de pruebas, de punta a punta, con datos de prueba del SAT.

**Prerrequisitos**: stack `pruebas` desplegado con la función `admin`; bootstrap redesplegado con la
versión de esta rama (D-010); usuario `-admin` en Atlas ([atlas.md](../../docs/runbooks/atlas.md));
catálogos del SAT cargados (spec 005); secreto de SW cargado ([sw.md](../../docs/runbooks/sw.md));
sesión de operador y función `vt` ([bootstrap.md](../../docs/runbooks/bootstrap.md), paso 5).

| # | Paso | Esperado | Criterio |
|---|---|---|---|
| 1 | `vt POST /v1/admin/emisores '{"rfc":"EKU9003173C9","nombre":"ESCUELA KEMPER URGATE","regimen_fiscal":"601","codigo_postal":"42501","series":{"ingreso":"FA"}}'` | 201, `completitud.ingreso.motivos = ["sin_csd"]` | US1 |
| 2 | Repetir el paso 1 | 409 `already_exists` | US1 |
| 3 | `vt POST /v1/admin/emisores '{"rfc":"XIQB891116QE4","nombre":"X","regimen_fiscal":"601","codigo_postal":"42501"}'` | 422, `regimen_fiscal` no aplica a persona física | US1 |
| 4 | Cargar el CSD de prueba de `EKU9003173C9` | 201 con `numero`; luego `completitud.ingreso.completo = true` | US3, SC-002 |
| 5 | Cargar el CSD de otro RFC | 422 sin llamar a SW | US3 |
| 6 | `vt POST /v1/admin/tenants '{"id":"qa","name":"QA","emisores":["EKU9003173C9"]}'` y `vt POST /v1/admin/tenants/qa/tokens` | 201; el token aparece solo ahí | US2 |
| 7 | `curl -H "x-api-key: <token>" "$API/v1/health"` | 200 | SC-001 |
| 8 | `vt DELETE /v1/admin/tenants/qa/tokens/<last4>`, esperar 6 min y repetir el paso 7 | 403 | SC-004 |
| 9 | `vt GET "/v1/admin/auditoria?resource=tenant/qa"` | registros de alta, token y revocación, sin el token | US6, SC-003 |
| 10 | Firmar con otro rol (p. ej. el de despliegue) | 403 de API Gateway | FR-001 |
| 11 | `vt GET /v1/admin/pac/saldo` | 200 con timbres | US7 |
| 12 | Revisar los logs de la función `admin` en CloudWatch | sin contraseñas, llaves ni tokens | SC-003 |
