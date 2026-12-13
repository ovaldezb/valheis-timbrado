# Portal de timbrado (specs 006 y 013)

Angular 22 (standalone, signals, Signal Forms, zoneless) con **Tailwind 4 + daisyUI 5 + Remix Icon**
sobre la API `/v1/admin/*`. Las decisiones
están en [`docs/decisiones.md`](../docs/decisiones.md) (D-026 y D-033) y la operación en
[`docs/runbooks/consola.md`](../docs/runbooks/consola.md).

```bash
pnpm install
pnpm test              # Vitest
pnpm test:coverage     # umbral: 80 % de líneas
pnpm lint              # angular-eslint, incluye accesibilidad de templates
pnpm format:check
pnpm build             # dist/consola/browser
```

## Estilo

- Tema daisyUI `cisco` en `src/styles.css`: colores sólidos (midnight `#0D274D`, azul `#1D69CC`,
  Cisco blue `#049FD9`), sin degradados; contraste AA en cada par de texto y fondo. Si cambias un
  color, verifica el contraste (≥ 4.5:1 para texto).
- Componentes de daisyUI (`btn`, `card`, `table`, `alert`, `badge`, `stats`, `drawer`, `toggle`,
  `skeleton`) y utilidades propias: `page-title`, `section-title`, `field-label`, `field-error`,
  `lift` y `table-box`.
- Íconos: `<i class="ri-…" aria-hidden="true"></i>`, y siempre con un texto visible o en `sr-only`
  al lado.
- Animaciones: `motion-safe:animate-entrada | animate-aparece | animate-desliza`, más las
  transiciones entre rutas. Se apagan con `prefers-reduced-motion`.
- `app-sello` es la firma visual: una roseta de seguridad como la de los documentos fiscales. Su anillo
  muestra un avance o una vigencia, y solo "cae" (`estampar`) cuando algo acaba de quedar aceptado. Es
  decorativo: al lado va lo mismo con palabras.
- `app-ayuda` explica un término (cursor, foco o toque) y `app-secreto` tapa un valor hasta que se pide.
- Sin estilos por componente: todo con clases en el template.

## Verla sin AWS

```bash
pnpm demo              # http://localhost:4200, con datos simulados
```

Entra por `src/demo/main.ts`, que cambia Cognito y la API por dobles con datos inventados
(`src/demo/servidor.ts`). No pide usuario, no sale a la red y los cambios se pierden al recargar. Con
`?rol=cliente` o `?rol=super` se ve como cada rol. No forma parte del build de producción.

## Desarrollo local contra pruebas

La app lee `/config.json` al arrancar (el despliegue lo genera con los outputs del stack). Para
desarrollo, crea `public/config.json` (está en `.gitignore`) con los valores de pruebas:

```bash
aws cloudformation describe-stacks --stack-name valheis-timbrado-pruebas --region us-east-1 \
  --query 'Stacks[0].Outputs' > /tmp/outputs.json
../scripts/console-config.sh pruebas us-east-1 /tmp/outputs.json > public/config.json
pnpm start
```

`localhost:4200` no está en la CSP ni en CORS del ambiente, así que las llamadas a la API fallan desde
local; el inicio de sesión con Cognito sí funciona. Para probar la API, usa la consola desplegada.

## Estructura

- `core/config.ts`: lee y valida `config.json`.
- `core/auth/`: `AuthGateway` (puerto) + `AmplifyAuthGateway` (Cognito) + `AuthStore` (estado) + guards.
- `core/api/`: `SignedHttp` (puerto) + `Aws4SignedHttp` (SigV4) + `AdminApi` (una función por operación).
- `core/auth/sesion-store.ts`: rol y permisos de quien entró. Una página nueva lleva `permisoGuard` en
  `app.routes.ts` y su entrada en el menú de `shell.ts`; quien protege es la API.
- `shared/certificado.ts`: lee un `.cer` en el navegador para avisar de uno equivocado antes de enviarlo.
- `features/`: una carpeta por pantalla. `shared/`: errores, paginación y utilidades.
- `shared/graficas/`: `app-grafica-linea` y `app-grafica-barras` (SVG propio, con teclado y tabla),
  `regresion.ts` (mínimos cuadrados con efecto del día de la semana) y `pronostico.ts` (cierre del mes
  y alcance del saldo). Ver D-032.
- Las implementaciones concretas solo se eligen en `app.config.ts`.
