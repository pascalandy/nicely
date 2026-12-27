<!-- sha256:50974d55cc1ea02afb0bca6e65e8c05e2c79cc4ed1ebb55d2fc4af755167d4ff of README.md -->
# Nicely

[English](../../../README.md) · [Français (Canada)](../fr-CA/README.md) · **Español**

![Dibujo isométrico de una persona en su escritorio, junto a un lago, que toma unas pinzas de un tablero de herramientas](../../assets/hero-v2a.png)

Una caja de herramientas de línea de comandos, seleccionada con cuidado, que las personas y los agentes de IA usan igual de bien. El comando es `ncly`.

Las cuatro páginas principales están traducidas, pero `ncly` y el resto de la documentación están en inglés.

## Instalar

En macOS:

```bash
brew install pascalandy/tap/ncly
```

En Linux, instale el archivo comprimido desde la [página de versiones](https://github.com/pascalandy/nicely/releases).
Cada versión incluye `ncly` y su proveedor integrado, `skill`.
En una copia del repositorio, `just install` compila `ncly` y todos los proveedores externos de Nicely.
Consulte [Instalar Nicely](instalacion.md) para ver los pasos en Linux, el autocompletado del shell y los proveedores independientes.

## Configurar su agente

Agregue esta línea a las instrucciones de su agente, como `AGENTS.md` o `CLAUDE.md`:

```text
When asked to use nicely, run ncly skill view nicely
```

Si su agente carga skills, copie toda [la carpeta use-nicely](../../../skills/use-nicely/), incluida `references/`, en su carpeta de skills.
Después, su agente llama a `ncly` por su cuenta cuando usted le pide una tarea que un proveedor sabe hacer.

## Usar

Pídale a su agente:

```text
Use nicely to <your task>.
```

O explore directamente los comandos instalados:

```bash
ncly --help
ncly describe --json
ncly doctor
```

En una terminal, los comandos muestran un formulario cuando falta un valor. Con `--json --no-input`, responden en JSON estructurado.
`--help`, `--version` y `ncly completion` siempre producen texto.

## Qué incluye Nicely

Nicely combina un core pequeño en Go con proveedores externos llamados `ncly-<slug>`:

- Los comandos del core: `auth`, `completion`, `describe`, `doctor` y `run`, además del proveedor integrado `skill`
- Los proveedores de Nicely, en `providers/`, para tareas como la transcripción, el video, el audio y los archivos PDF
- Proveedores externos independientes, creados con la plantilla de Copier, como `ncly-video-convert` y `ncly-image-shrink`

Consulte [los proveedores de Nicely](../../reference/providers.md) (en inglés) para ver la lista completa, los requisitos, las claves y el estado de las verificaciones.

## Claves

Un proveedor que llama a un servicio de pago o privado necesita una clave, y una persona debe darle acceso.
Guarde la clave en el llavero del sistema, o pase `<SERVICE>_API_KEY` con un gestor de secretos como `fnox exec`:

```bash
ncly auth login deepgram
ncly auth grant deepgram transcript
```

Nicely nunca escribe claves en archivos de configuración.
Consulte [Administrar claves y accesos](claves-y-accesos.md) para el uso con SSH, la revocación y el diagnóstico.

## Documentación

Empiece por el [mapa de la documentación](../../INDEX.md) (en inglés), o vaya directamente a una guía.

En español:

- [Instalar Nicely](instalacion.md): Homebrew, archivos comprimidos para Linux, autocompletado y compilación desde el repositorio
- [Administrar claves y accesos](claves-y-accesos.md): llavero del sistema, variables de entorno y accesos por proveedor
- [Cómo funciona Nicely](como-funciona-nicely.md): core mínimo, dos formas de uso, plantilla de proveedor y niveles de verificación

En inglés:

- [Comandos y skills](../../reference/commands.md): comandos del core, opciones globales, skills integrados y cancelación
- [Proveedores de Nicely](../../reference/providers.md): todos los proveedores del repositorio y los comandos para explorarlos
- [Agregar un proveedor oficial](../../how-to/official-provider.md): proponer o crear un proveedor para una CLI o una API HTTP

## Privacidad

Las versiones actuales no envían telemetría.
`ncly` se conecta a un servicio externo solo cuando un comando que usted ejecuta lo necesita, como Deepgram para `ncly transcript`.
La decisión [D085](../../explanation/decisions/D085-logging-and-telemetry.md) (en inglés) prevé un registro local estructurado y telemetría seudónima antes de la v1.0.0. La telemetría estará activada de forma predeterminada, pero usted podrá desactivarla.

## Contribuir

Los issues y los pull requests son bienvenidos. Las páginas enlazadas en esta sección están en inglés.
Lea [AGENTS.md](../../../AGENTS.md) para conocer el flujo de trabajo y las verificaciones del repositorio. El [plan del proyecto](../../../plan/01-project.md) presenta las etapas en curso.

Para contribuir con un proveedor oficial, empiece por [la solicitud](../../how-to/official-provider.md#the-prompt).
Los autores siguen [el skill de destilación](../../../.agents/skills/distill-a-provider/SKILL.md) y [verifican su trabajo](../../how-to/official-provider.md#check-the-work-at-each-step).
Los revisores usan la [lista de verificación](../../../.agents/skills/distill-a-provider/review.md).

## Licencia

MIT. Consulte [LICENSE](../../../LICENSE).
