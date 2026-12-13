# Implementation Plan: Un solo portal con roles, alta guiada, CSD y reportes

**Branch**: `013-portal-roles` | **Date**: 2026-12-12 | **Spec**: [spec.md](./spec.md)

**Depende de**: spec 012 (gráficas y regresión).

## Summary

La consola y `/v1/admin/*` siguen siendo uno solo. Se agrega una capa de autorización entre la
identidad (Cognito + IAM, D-026) y los casos de uso. Decisión en D-033.

## Diseño

- **`internal/acceso`**: roles, permisos y sesión. Funciones puras, sin AWS ni base.
- **`internal/handler/admin`**: tabla de rutas con permiso y alcance (`plataforma`, `porTenant`,
  `porEmisor`, `filtrado`). Un solo punto autoriza; los casos de uso reciben un `Filtro` ya acotado.
- **`internal/admin/usuarios.go`**: registro de usuarios. Puertos `UsuarioRepo` (MongoDB) y
  `Directorio` (Cognito, en `internal/directorio`).
- **`internal/admin/reportes.go`**: periodo contra el anterior, desde la bitácora.
- **Consola**: `SesionStore` carga `GET /v1/admin/yo`; menú, rutas y acciones salen de los permisos.

## Infraestructura

- `AdminRole` gana cinco acciones de Cognito sobre el user pool de la consola. Ya caben en el límite de
  permisos: el stack de arranque no cambia.
- Colección `usuarios` con índice único por correo. El usuario de Atlas `-admin` necesita
  `readWrite@<db>.usuarios`.

## Constitution Check

Requiere la enmienda 3.1.0 del Principio V: la administración la usan también los clientes, con su rol y
acotados a su tenant. Un token de tenant sigue sin dar acceso a la administración.
