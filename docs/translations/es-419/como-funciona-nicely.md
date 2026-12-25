<!-- sha256:87574bda5fee2327629bf6954e4ead5e2dd1c5fdaa99588a99e350218703d58f of docs/explanation/how-nicely-works.md -->
# Cómo funciona Nicely

[English](../../explanation/how-nicely-works.md) · [Français (Canada)](../fr-CA/comment-fonctionne-nicely.md) · **Español**

¿Por qué Nicely combina un core pequeño, proveedores externos, un contrato común y varios niveles de verificación?

Las páginas enlazadas aquí están en inglés.

## Un core mínimo y proveedores que se agregan

Nicely sigue el espíritu de Pi v1: un host mínimo, sin lógica de dominio, con proveedores que realizan las tareas del usuario.
El core se encarga del descubrimiento, la validación de argumentos, la ayuda y el autocompletado. También ofrece `describe`, `doctor`, `auth` y `run`.
Solo `skill` se compila dentro de `ncly`, porque los agentes necesitan los skills `nicely` integrados antes de llamar a cualquier otra cosa.

Un proveedor externo es un ejecutable llamado `ncly-<slug>`.
Está junto a su manifiesto (`ncly-<slug>.toml`), sus catálogos (`ncly-<slug>.locales/`) y su skill (`ncly-<slug>.skill/`).
El core lo descubre en `~/.local/share/nicely/extensions/` y en `PATH`.
Agregar una herramienta nunca modifica el core.
Un proveedor solo agrega comandos. Nunca cambia el comportamiento del core ni de otro proveedor.
Consulte [Architecture](../../reference/architecture.md) para ver el diagrama completo de capas y el mapa de paquetes.

## Un solo programa, dos formas de uso

Las personas y los agentes de IA llaman a los mismos comandos y obtienen los mismos resultados.
En una terminal, si falta un argumento obligatorio, se abre un formulario breve. Después aparece el comando equivalente, precedido de `Next time:`.
En un pipe, o con `NCLY_NO_INPUT=1`, la misma llamada termina con el código 2 y `USAGE_INVALID`. Una sugerencia muestra el comando completo.
Con `--json` o `NCLY_JSON=1`, un comando escribe una línea JSON en stdout, o un error estructurado en stderr.
`--help`, `--version` y `ncly completion` siempre producen texto.
Los agentes se guían por los códigos de salida, los códigos de error estables y los comandos de `next`, no por los mensajes.

## Nombres de proveedores y dominios compartidos

Un proveedor con el nombre de una herramienta pone ese nombre primero, como `ncly qpdf check` o `ncly ffmpeg convert`.
La decisión [D071](../../explanation/decisions/D071-tool-named-providers.md) explica este criterio para los proveedores oficiales.
Los proveedores independientes también pueden compartir un dominio, cada uno con su propio slug. Por ejemplo, `video convert` viene de `ncly-video-convert`, y `video subtitle` viene de `ncly-video-subtitle`.
Aun así, cada uno aísla sus tablas de configuración, sus componentes de doctor, sus skills y sus accesos a claves bajo su propio slug.
Cuando varias herramientas destiladas sirven para la misma tarea, [D084](../../explanation/decisions/D084-task-ladders.md) prevé una cadena de respaldo en un proveedor. El [grafo de herramientas](../../tool-graph/README.md) no ordena las herramientas por preferencia.

## Plantilla de proveedor y verificación

`copier.yml` y `template/` generan repositorios de proveedores independientes fijados a una versión específica del SDK.
Esos repositorios comparten el mismo kit de pruebas en Go (`sdk/providertest`), los mismos analizadores (`sdk/analysis`) y los mismos controles de repositorio (`sdk/providerrepo`).

Tres mecanismos mantienen la fiabilidad de los proveedores entre compilaciones:

- **Controles de simulación y publicación.** El kit de pruebas ejecuta los ejemplos del manifiesto en [ejecuciones aisladas](../../reference/contract/owned-runs.md) de las variables de entorno de quien las invoca. Verifica que una simulación prediga los efectos reales y que los códigos de error declarados coincidan con los alcances del manifiesto. Consulte [Test kit](../../reference/contract/test-kit.md) y [Acceptance cases](../../reference/contract/acceptance-cases.md).
- **Control final tipado.** Un proveedor independiente registra su preparación y sus revisiones independientes en `intake.toml` y `review.toml`. `just finish` rechaza una observación abierta o una vista desactualizada. `just update VERSION` actualiza un repositorio antiguo. Consulte [Finish gate](../../reference/contract/finish-gate.md) y [Provider repository](../../reference/contract/provider-repository.md).
- **Modelos formales y analizadores.** `just lint` ejecuta analizadores personalizados de `nicelyvet`, como `sharedstream` y `callerenv`. `just verify-models` verifica los modelos TLA+ de `verification/tlc.json` con un binario TLC verificado con SHA-256. `just check` lee su registro guardado en el repositorio, sin conexión. Consulte [Analyzers](../../reference/contract/analyzers.md) y [Formal models](../../reference/contract/formal-models.md).

Los proveedores oficiales de `providers/` siguen los pasos de destilación descritos en [Add an official provider](../../how-to/official-provider.md).
El trabajo en curso está en el [plan del proyecto](../../../plan/01-project.md), y las ideas aplazadas, en [Deferred ideas](../../reference/ideas.md).
