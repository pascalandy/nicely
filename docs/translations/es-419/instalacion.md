<!-- sha256:3236ad33e5459a92edec8b2516463cbc80509c1b4a4ab9b596bc8cfc0d9bf298 of docs/how-to/installation.md -->
# Instalar Nicely

[English](../../how-to/installation.md) · [Français (Canada)](../fr-CA/installation.md) · **Español**

¿Cómo se instala `ncly` en macOS o Linux, con el autocompletado del shell y los proveedores?

Las versiones publicadas en Homebrew y GitHub incluyen `ncly` y su proveedor integrado, `skill`.
Para instalar los proveedores externos de este repositorio, compílelos desde una copia del repositorio con `just install`.
La página [Proveedores de Nicely](../../reference/providers.md) (en inglés) contiene la lista completa.

## Instalar

En macOS:

```bash
brew install pascalandy/tap/ncly
```

En Linux, descargue el archivo comprimido de su arquitectura desde la [página de versiones](https://github.com/pascalandy/nicely/releases).
Extraiga el archivo en una carpeta vacía y luego instale `ncly` y sus archivos de autocompletado:

```bash
install -Dm755 ncly ~/.local/bin/ncly
install -Dm644 completions/ncly.bash ~/.local/share/bash-completion/completions/ncly
install -Dm644 completions/_ncly ~/.local/share/zsh/site-functions/_ncly
install -Dm644 completions/ncly.fish ~/.config/fish/completions/ncly.fish
```

Verifique la instalación:

```bash
ncly --version
ncly doctor
```

## Autocompletado del shell

Homebrew instala automáticamente el autocompletado para zsh, bash y fish.
Los comandos para Linux de la sección [Instalar](#instalar) escriben en las carpetas predeterminadas de cada shell.
Asegúrese de que `~/.local/bin` esté en su `PATH`.
Si usa carpetas XDG personalizadas, copie los archivos de autocompletado en las carpetas que lee su shell.
En zsh, agregue `fpath=(~/.local/share/zsh/site-functions $fpath)` a `~/.zshrc` antes de que se ejecute `compinit`.

Para una configuración manual, ejecute `ncly completion <shell> --help`:

- En bash, ejecute `eval "$(ncly completion bash)"`, porque bash 3.2 de macOS ignora `source <(...)`. Instale `bash-completion` para bash 3.2, o `bash-completion@2` para bash 4.2 y versiones posteriores
- En zsh, ejecute `eval "$(ncly completion zsh)"` después de `compinit`, porque el script llama a `compdef`
- En fish, escriba el resultado de `ncly completion fish` en `~/.config/fish/completions/ncly.fish`

## Compilar desde el repositorio

En una copia del repositorio, con Go y `just`, ejecute `just install`.
El comando compila `ncly` en `~/.local/bin/`, o en `$XDG_BIN_HOME` si esa variable contiene una ruta absoluta.
También compila todos los proveedores externos de `providers/` en `~/.local/share/nicely/extensions/`. Si `XDG_DATA_HOME` contiene una ruta absoluta, usa `$XDG_DATA_HOME/nicely/extensions/`.

Para compilar objetivos específicos, indique `ncly` o los nombres de las carpetas de proveedores:

```bash
just install agent
just install ncly qpdf ffmpeg
```

Un objetivo desconocido detiene el comando antes de compilar y muestra los nombres válidos.
Ejecute `ncly doctor <provider>` para verificar los programas requeridos y la configuración de cada proveedor.

## Proveedores fuera de Nicely

Un proveedor independiente, como `ncly-video-convert`, se instala desde una etiqueta de versión de su propio repositorio con Go y `just`.
Lea [Release and install](../../reference/contract/providers.md#release-and-install) (en inglés) para ver los comandos exactos.
Los agentes pueden ejecutar `ncly skill view nicely-providers` para ver los pasos de instalación, compilación y eliminación.
