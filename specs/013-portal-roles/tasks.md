# Tareas: portal por roles (spec 013)

- [x] Roles, permisos, usuarios y tabla de rutas en la API, con pruebas de aislamiento
- [x] Directorio de Cognito, índices de MongoDB y permisos IAM
- [x] Reportes contra el periodo anterior
- [x] Portal: sesión, permisos, menú, alta guiada, certificados, reportes, usuarios y tokens
- [x] Pruebas del portal y demo con los dos roles
- [x] D-033 en docs/decisiones.md
- [x] Contrato: rutas nuevas en specs/003-admin-api/contracts/admin.openapi.yaml
- [x] Constitución 3.1.0, Principio V
- [x] docs/runbooks/consola.md (primeros super administradores) y docs/runbooks/atlas.md (colección usuarios)
- [x] README de web y docs/para-omar.md
- [x] Lighthouse y movimiento reducido en las páginas nuevas
- [x] Integración con la spec 009: las cancelaciones no cuentan en reportes ni tendencias, y se ven en
  Operación con su filtro

## Antes de desplegar, en este orden

1. Atlas: `readWrite` sobre `usuarios` para el rol de administración (`--role` reemplaza la lista completa).
   Sin él, todos reciben 503.
2. Desplegar y crear índices.
3. Registrar a los primeros super administradores desde el rol operador, con `POST /v1/admin/usuarios`.
   Los usuarios actuales de Cognito no entran hasta registrarse.
