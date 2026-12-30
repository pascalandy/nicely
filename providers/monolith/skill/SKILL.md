---
name: monolith
description: Save a local web page as one HTML file that holds its images, styles, scripts, fonts, and media, to mail or archive it, with or without each kind of asset, and cut off from the internet.
---

# monolith

monolith is free and local. It needs no account or key. Version 2.10.1 or newer is required.
Run `ncly describe monolith save --json` for flags, result schemas, and declared error codes.

- Use `ncly monolith save` when a page and its files must travel as one file. Examples are a report to mail and an export to archive
- Pass a local path or a URL such as `file:///tmp/my%20page.html`. Only an empty host or `localhost` is allowed. Omit credentials, ports, queries and fragments. The command never downloads a page or an asset
- Rebasing relative links and files from an existing local directory exposes its absolute path in the saved base element
- Unwrapping fallback markup shows `noscript` content even when scripts run
- Leave out a kind of asset for a smaller file. Without scripts, a page is safer to pass on
- `remote_assets` counts the files that the page still loads from the web. When it is not 0, the page is not complete offline. Isolate the page to forbid those loads
- `local_links` counts links and forms that point to files of this computer. They break elsewhere, and they show folder names, so check them before you share the page
- `outside_files` counts embedded files from outside the folder of the page. A page from someone else can name private files, so check it before you share the result
- Missing local files fail with `MONOLITH_ASSET_MISSING`, because monolith alone would drop them and report success
- `replaced_characters` counts characters that a page, frame, script, or stylesheet lost to a wrong encoding
- A file that a script loads by itself is neither embedded nor counted. Open the result in a browser when the page depends on scripts
- Dry-run checks the full page without writing anything. Replacing an existing output file requires confirmation or force
