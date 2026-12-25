<!-- sha256:5fb62746cdd6743272b49c41e75357ebfc48559450fcc066d64a9db3369e77b2 of docs/how-to/keys.md -->
# Administrar claves y accesos

[English](../../how-to/keys.md) · [Français (Canada)](../fr-CA/cles-et-acces.md) · **Español**

¿Cómo se guardan las claves de API, se pasan con un gestor de secretos y se da acceso a los proveedores?

En Nicely, las claves quedan en manos de la persona.
Están en el llavero del sistema o en variables de entorno `<SERVICE>_API_KEY`, nunca en archivos de configuración ni en opciones.
El core entrega una clave a un proveedor solo después de que una persona le da acceso explícitamente.

## Guardar una clave en el llavero

Ejecute `ncly auth login` con el nombre del servicio:

```bash
ncly auth login deepgram
```

En una terminal, Nicely pide una confirmación `[y/N]` antes de reemplazar una clave existente y después lee la nueva clave en un campo oculto.
Para leer la clave desde un archivo o un pipe sin mostrarla, agregue `--stdin`:

```bash
ncly auth login deepgram --stdin < /path/to/key
```

Para eliminar una clave guardada, ejecute `ncly auth logout <service>`.

## Usar una variable de entorno o un gestor de secretos

Exporte `<SERVICE>_API_KEY`, como `DEEPGRAM_API_KEY`, para usarla en lugar de la clave del llavero.
Este método funciona por SSH y en máquinas Linux sin un llavero de escritorio.
Con `fnox`, ejecute un comando sin guardar secretos en el disco:

```bash
fnox exec --only DEEPGRAM_API_KEY --if-missing error -- \
  ncly transcript run youtube --url "https://www.youtube.com/watch?v=VIDEO_ID"
```

El acceso sigue siendo obligatorio cuando la clave viene de una variable de entorno.

## Dar y revocar el acceso de un proveedor

En una terminal, dé acceso a la clave de un servicio a un proveedor instalado:

```bash
ncly auth grant deepgram transcript
```

Cada vez que da acceso, debe escribir una confirmación `[y/N]` en una terminal.
El acceso queda vinculado a la ruta exacta del ejecutable donde `ncly` encontró el proveedor.
Otro programa con el mismo nombre, ubicado antes en `PATH`, no hereda ningún acceso. Falla con `KEY_NOT_GRANTED` si el comando necesita esa clave.
Ejecute `ncly auth grant` en una terminal para reemplazar el acceso. La confirmación muestra la ruta anterior y la nueva.
Una actualización de Homebrew detrás del mismo enlace simbólico conserva el acceso.

Puede revocar un acceso en cualquier momento:

```bash
ncly auth revoke deepgram transcript
```

## Verificar las claves y los accesos

Verifique cada clave declarada, su origen y los proveedores con acceso, sin mostrar su valor:

```bash
ncly auth status
ncly doctor
```

Si un comando no tiene el acceso necesario, devuelve uno de estos tres códigos de error:

- `KEY_NOT_GRANTED`: ninguna persona dio acceso a ese servicio para esa ruta de proveedor. Sin acceso, el comando no busca la clave
- `AUTH_MISSING`: la clave no está en la variable de entorno ni en el llavero
- `KEYRING_UNAVAILABLE`: el llavero del sistema no responde

Un proveedor puede declarar una clave como opcional en su manifiesto.
`ncly describe <command> --json` muestra las claves obligatorias y opcionales de cada comando.
