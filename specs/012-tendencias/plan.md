# Implementation Plan: Tendencias de la operación en la consola

**Branch**: `012-tendencias` | **Date**: 2026-12-12 | **Spec**: [spec.md](./spec.md)

## Summary

La API entrega la serie y la consola calcula la regresión y dibuja. Decisión en D-032.

## Technical Context

- **API**: `Service.Tendencia` (`internal/admin`) valida el rango y rellena los huecos;
  `EventosStore.Serie` (`internal/mongodb`) agrupa con `$dateTrunc`. La ruta entra en
  `ANY /v1/admin/{proxy+}`: sin cambios de infraestructura, permisos, índices ni colecciones.
- **Consola**: SVG propio en `shared/graficas/`, sin dependencias nuevas. La matemática
  (`regresion.ts`, `pronostico.ts`) son funciones puras.
- **Pruebas**: `go test` (servicio, handler, mongo:8) y Vitest.

## Modelo

`y = nivel(día de la semana) + pendiente · día`, por mínimos cuadrados. Con menos de 21 días se usa una
recta simple; con menos de 7, nada. Si la pendiente no pasa la prueba t de 95 %, se proyecta el nivel.
Los intervalos son de predicción y suponen errores independientes entre días.

## Constitution Check

Sin secretos ni datos de clientes; solo lectura; sin cambio en el contrato `/v1` de los clientes.
