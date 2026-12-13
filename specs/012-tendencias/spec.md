# Feature Specification: Tendencias de la operación en la consola

**Feature Branch**: `012-tendencias`

**Created**: 2026-12-12

**Status**: Implementada; pendiente de validar en el ambiente de pruebas

**Input**: mejorar la consola con animaciones, gráficas, tendencias y regresión lineal.

## User Scenarios & Testing *(mandatory)*

**Actor**: el operador de la plataforma, en la consola.

### User Story 1 - Saber hacia dónde va el timbrado (Priority: P1)

Al entrar, el operador ve los timbres por día de las últimas 4 o 12 semanas, si la tendencia sube,
baja o no es clara, con cuántos cerraría el mes y hasta qué fecha alcanza el saldo del PAC.

**Acceptance Scenarios**:

1. **Given** 4 semanas con volumen creciente, **When** abre Inicio, **Then** lee "Al alza" con el cambio
   por semana, y ve la recta, 14 días proyectados y su intervalo de 95 %.
2. **Given** una serie sin cambio distinguible del ruido, **Then** lee "Sin tendencia clara" y el promedio.
3. **Given** menos de 7 días completos, **Then** lee que faltan días y no ve proyección, cierre ni alcance.
4. **Given** un ambiente sin solicitudes, **Then** ve qué dar de alta para empezar.

### User Story 2 - Detectar un deterioro (Priority: P1)

El operador ve si sube el porcentaje de solicitudes con fallo o la latencia p95 del PAC.

**Acceptance Scenarios**:

1. **Given** más volumen con el mismo porcentaje de fallos, **Then** no se marca un alza de fallos.

### User Story 3 - Ubicar cuándo fallaron (Priority: P2)

En Operación, el operador ve timbrados y fallos por hora (24 horas) o por día (7 y 30 días).

### User Story 4 - Ver la consola sin AWS (Priority: P3)

Quien desarrolla abre la consola con datos simulados, sin usuario ni red.

## Requirements *(mandatory)*

- **FR-001**: `GET /v1/admin/operacion/tendencia` entrega solicitudes, timbrados, fallos y latencia p95
  por día (máximo 92 días) o por hora (máximo 7 días), en hora de la Ciudad de México y sin huecos.
- **FR-002**: Cada punto indica si está completo. El día en curso no entra en la regresión.
- **FR-003**: Las cancelaciones no cuentan como solicitudes.
- **FR-004**: La tendencia descuenta el efecto del día de la semana y solo se afirma con 95 % de confianza.
- **FR-005**: Toda estimación se presenta como tal, con su intervalo cuando se muestra el cierre o la
  proyección.
- **FR-006**: Cada gráfica se puede leer con puntero, con teclado y como tabla.
- **FR-007**: Con `prefers-reduced-motion` no hay animaciones.
- **FR-008**: La serie no incluye datos de tenants, emisores ni receptores.
- **FR-009**: El modo demo no forma parte del build de producción y avisa que los datos son simulados.

## Fuera de alcance

Tendencia por tenant o por emisor, alarmas a partir de la tendencia, días inhábiles y estacionalidad
mensual (cierres de mes, aguinaldos).
