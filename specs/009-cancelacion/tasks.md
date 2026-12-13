# Tareas: spec 009

- [X] T001 Spec y decisión D-029 (lectura de la documentación de SW: cancelación V1/V2, relacionados, consulta de estatus, códigos de folio)
- [X] T002 Dominio: cancelación idempotente, una viva por CFDI, consulta previa, sustitución, códigos del SAT, acuse, seguimiento; pruebas
- [X] T003 Adaptador de SW: cancelación por UUID, relacionados, consulta SOAP del SAT; pruebas con las respuestas documentadas
- [X] T004 Mongo: `cancelaciones`, índices, resumen en el comprobante, `cancelados` en el uso; pruebas de integración contra mongo:8
- [X] T005 Handlers y función `seguimiento`; pruebas
- [X] T006 `serverless.yml` (rutas, función, IAM, alarmas) y lista blanca de IAM
- [X] T007 Contrato, guía para integradores, runbooks, README y `docs/para-omar.md`
- [X] T010 Revisión del PR #11: solo cancela el tenant que timbró (FR-002, D-029), con su prueba
- [X] T011 Integración con la spec 011: sello desde `comprobantes.xml`, acuse en la base y en la respuesta (`acuse`), sin S3
- [X] T012 Prueba de humo de las rutas nuevas, con reintento ante la ruta sin publicar
- [ ] T008 (administrador) Agregar `readWrite@<db>.cancelaciones` al usuario de Atlas `-cfdi` ([atlas.md](../../docs/runbooks/atlas.md) §3) y desplegar en pruebas: `migrate` crea los índices `cancelaciones_*`. El stack de arranque no cambia
- [ ] T009 (pruebas con SW real) Timbrar y cancelar con `EKU9003173C9`: motivo 02 sin aceptación, motivo 01 con sustitución, un CFDI con un REP vigente (`no_cancelable`) y uno recién timbrado (205). Confirmar el formato real de la respuesta y del SOAP de pruebas
