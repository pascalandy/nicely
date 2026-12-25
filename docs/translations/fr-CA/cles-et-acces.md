<!-- sha256:5fb62746cdd6743272b49c41e75357ebfc48559450fcc066d64a9db3369e77b2 of docs/how-to/keys.md -->
# Gérer les clés et les accès

[English](../../how-to/keys.md) · **Français (Canada)** · [Español](../es-419/claves-y-accesos.md)

Comment enregistrer des clés d'API, les fournir avec un gestionnaire de secrets et en donner l'accès aux providers?

Avec Nicely, c'est l'humain qui garde les clés.
Elles se trouvent dans le trousseau du système ou dans des variables d'environnement `<SERVICE>_API_KEY`, jamais dans un fichier de configuration ni une option.
Le core transmet une clé à un provider seulement après qu'un humain a donné l'accès à ce provider.

## Enregistrer une clé dans le trousseau

Lancez `ncly auth login` avec le nom du service :

```bash
ncly auth login deepgram
```

Dans un terminal, Nicely demande une confirmation `[y/N]` avant de remplacer une clé existante, puis lit la nouvelle clé dans un champ masqué.
Pour lire la clé à partir d'un fichier ou d'un pipe sans l'afficher, ajoutez `--stdin` :

```bash
ncly auth login deepgram --stdin < /path/to/key
```

Pour supprimer une clé enregistrée, lancez `ncly auth logout <service>`.

## Utiliser une variable d'environnement ou un gestionnaire de secrets

Exportez la variable `<SERVICE>_API_KEY`, comme `DEEPGRAM_API_KEY`, pour qu'elle ait priorité sur le trousseau du système.
Cette méthode fonctionne par SSH et sur une machine Linux sans trousseau de bureau.
Avec `fnox`, lancez une commande sans écrire de secret sur le disque :

```bash
fnox exec --only DEEPGRAM_API_KEY --if-missing error -- \
  ncly transcript run youtube --url "https://www.youtube.com/watch?v=VIDEO_ID"
```

L'accès reste obligatoire quand la clé vient d'une variable d'environnement.

## Donner et retirer l'accès à un provider

Dans un terminal, donnez à un provider installé l'accès à la clé d'un service :

```bash
ncly auth grant deepgram transcript
```

Pour donner un accès, il faut taper une confirmation `[y/N]` dans un terminal.
L'accès est lié au chemin exact de l'exécutable où `ncly` a trouvé le provider.
Un autre programme du même nom, placé plus tôt dans `PATH`, n'hérite d'aucun accès. Il échoue avec `KEY_NOT_GRANTED` si la commande a besoin de cette clé.
Lancez `ncly auth grant` dans un terminal pour remplacer l'accès. La demande de confirmation affiche alors l'ancien chemin et le nouveau.
Une mise à jour Homebrew derrière le même lien symbolique conserve l'accès.

Vous pouvez retirer un accès à tout moment :

```bash
ncly auth revoke deepgram transcript
```

## Vérifier les clés et les accès

Vérifiez chaque clé déclarée, sa source et les providers qui y ont accès, sans afficher sa valeur :

```bash
ncly auth status
ncly doctor
```

Si une commande n'a pas accès à la clé, elle renvoie un de ces trois codes d'erreur structurés :

- `KEY_NOT_GRANTED` : aucun humain n'a donné l'accès à ce service pour ce chemin de provider. Sans accès, la commande ne cherche pas la clé
- `AUTH_MISSING` : la clé n'est ni dans la variable d'environnement ni dans le trousseau
- `KEYRING_UNAVAILABLE` : le trousseau du système ne répond pas

Un provider peut déclarer une clé facultative dans son manifeste.
`ncly describe <command> --json` indique les clés obligatoires et facultatives de chaque commande.
