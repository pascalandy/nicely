# eagle provider spec

`eagle` is a first-party external provider, built as `ncly-eagle` from this folder.
It lists Eagle 4 folders and generates resumable image descriptions through LM Studio.
It follows the [contract](../../docs/reference/contract.md).

## Scope and boundaries

`eagle` talks to two local HTTP services over loopback by default:

- Eagle 4 Local Web API v2 at `http://127.0.0.1:41595/api/v2`
- LM Studio Local REST API v1 at `http://127.0.0.1:1234/api/v1`

Neither local service requires an API key by default, so `manifest.toml` declares no `requires.keys`.
Optional loopback tokens come only from `EAGLE_API_TOKEN` and `LM_STUDIO_API_TOKEN`, never from CLI flags, URLs, or logs.
No external CLI program is required on `PATH`.

## ncly eagle status

`status` is the doctor status command of `eagle`, as [Status command](../../docs/reference/contract/status-command.md) defines.

```
ncly eagle status [--live] [--timeout <duration>] [--json]
```

Without `--live`, `status` validates configured URLs locally without making network calls.
With `--live`, `status` probes `GET /api/v2/app/info`, `GET /api/v2/library/info`, and `GET /api/v1/models` within `--timeout`.
It reports `eagle.config`, `eagle.api`, and `eagle.lmstudio` check entries.

## ncly eagle folders

Lists folders from the active Eagle 4 library with their IDs, full slash paths, and item counts.

```
ncly eagle folders [--eagle-url <url>] [--timeout <duration>] [--json]
```

`folders` paginates `POST /api/v2/folder/get` and walks nested `children` arrays recursively.
Each returned folder carries `id`, `name`, `path`, `parent_id`, `image_count`, `descendant_image_count`, and `ambiguous_name`.

## ncly eagle describe

Generates image descriptions for one Eagle 4 folder through LM Studio and adds one marker tag to each updated item.

```
ncly eagle describe --folder <name-or-id-or-path> --tag <tag> --model <model> [flags] [--dry-run] [--json]
```

### Folder selection

- `--folder` matches by exact folder ID, then exact full slash path, then exact folder name.
- Missing matches fail with `EAGLE_FOLDER_NOT_FOUND` (exit 2).
- Multiple matching folder names fail with `EAGLE_FOLDER_AMBIGUOUS` (exit 2) and list every matching ID and path.
- `--include-subfolders` defaults to `false`.
  When enabled, `describe` queries each resolved folder ID separately via `POST /api/v2/item/get` and deduplicates items by ID.
  Eagle 4 treats multiple IDs in one `folders` filter as an intersection, so per-folder pagination avoids empty unions.
- Every item query uses `POST /api/v2/item/get` with a JSON array for `fields`.
  Eagle 4.0.0 rejects comma-separated `fields` on `GET /api/v2/item/get`.

### Safety, tags, and replacement

- Items that already contain `--tag` are always skipped (`already_tagged`), including during `--replace-existing` runs.
- By default, items with a non-empty `annotation` and no marker tag stay untouched and are reported separately in `already_described`.
- `--replace-existing` replaces existing descriptions on untagged items without keeping a local backup.
  Because replacement overwrites existing text, non-interactive runs require `--force` and interactive runs ask for confirmation (`CONFIRMATION_REQUIRED`, exit 2).
- Before every update attempt, including retries, `describe` re-reads the item via `POST /api/v2/item/get` and validates its ID and `tags` array.
  If `annotation` changed since scanning, or became non-empty in default mode, the item is counted as `concurrent_edit` and stays untouched.
- `describe` merges `--tag` into the fresh `tags` array and writes `annotation` and `tags` in one `POST /api/v2/item/update` call.
  Every existing tag is preserved, and no other tag is added.
- After each update, `describe` reads the item back and requires `--tag`.
  When Eagle saved the generated text without the tag, `describe` writes the tag again instead of counting a `concurrent_edit`.
- Failed, skipped, deleted, unsupported, or interrupted items are never tagged.

### Prompt, inference, and resilience

- Pass the description instruction through `--prompt <text>` or `--prompt-file <path>` (mutually exclusive; empty `--prompt` is rejected).
  When neither is set, `describe` uses a concise factual default prompt.
- Pre-flight calls `GET /api/v1/models` to verify model presence, vision capability, and supported `--reasoning` options.
  When a vision model exposes no reasoning setting, the default omits `reasoning`; passing `--reasoning` explicitly fails with `EAGLE_REASONING_UNSUPPORTED`.
- Inference runs strictly one image at a time against `POST /api/v1/chat` with `store: false`.
- Decoded JPEG, PNG, and GIF images apply EXIF orientation, composite transparent pixels on white, and downscale above `--max-image-dim` (default 1024 px).
  WebP items prefer Eagle's PNG thumbnail in `auto` mode and pass through directly only after RIFF/VP8 header validation.
  Non-stdlib formats (HEIC, RAW, PSD, TIFF, SVG) fall back to Eagle's local thumbnail preview in `auto` mode.
- Stray `<think>...</think>` blocks are stripped; unclosed reasoning blocks, empty replies, or outputs hitting `--max-tokens` fail the item without writing.
- Every Eagle and LM Studio HTTP call uses `--request-timeout` (default `120s`) and retries transient transport, 429, or 5xx errors up to `--retries` times (default `2`).
- `--max-consecutive-failures` (default `5`) counts consecutive service failures (transport, auth, thumbnail lookup, 429, 5xx, or a changed library) only.
  Per-item image or model content failures never block a resume.
- After a service failure, `describe` waits, then checks that Eagle serves the planned library and that LM Studio still offers the model.
  The wait starts at `--recovery-wait` (default `30s`) and doubles up to 5 minutes; each failed check counts as one more consecutive failure.
  With the defaults, a run waits 30s, 1m, 2m, and 4m before it stops. A successful item resets the count.
- `--item-attempts` (default `5`) bounds how often one run tries an item. Failed items are tried again after the others.
  A description that was generated but not saved is reused, without a new inference.
  An unreadable local image is not tried again. A pass that settles no item, with more failed items than `--max-consecutive-failures`, ends the attempts, because a setting is the likely cause.
- A run that stops early reports `stop_reason`: `deadline`, `service_failures`, or `library_changed`.
- `--limit` caps candidate items attempted per run for pilot runs.
- The tag in Eagle is the only record of progress.
  A crash or a restart of the machine therefore loses at most the item in flight.
- `SIGINT` or `SIGTERM` stops cleanly after aborting the in-flight request; rerunning the same command resumes from untagged items.
- `--dry-run` resolves the folder, inspects LM Studio capabilities, counts every disposition, and performs zero inference or writes.

### Flags

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `--folder` | string | required | Eagle folder ID, slash path, or unique name |
| `--tag` | string | required | Marker tag added after each successful update |
| `--model` | string | required | LM Studio model key |
| `--include-subfolders` | boolean | `false` | Include items from descendant subfolders |
| `--replace-existing` | boolean | `false` | Replace existing descriptions on untagged items without a backup |
| `--force` | boolean | `false` | Confirm replacing existing descriptions without prompting |
| `--prompt` | string | built-in | System prompt text sent to the vision model |
| `--prompt-file` | string | none | Regular UTF-8 file containing the system prompt |
| `--reasoning` | string | `off` | Reasoning effort: `off`, `low`, `medium`, `high`, `xhigh`, `on` |
| `--max-tokens` | integer | `512` | Maximum output tokens per image (`32` to `16384`) |
| `--temperature` | number | `0.2` | Sampling temperature (`0` to `1`) |
| `--max-image-dim` | integer | `1024` | Maximum edge in pixels for decoded images (`256` to `4096`) |
| `--image-source` | string | `auto` | Image selection mode: `auto`, `original`, `thumbnail` |
| `--request-timeout` | duration | `120s` | Per-request timeout for Eagle and LM Studio HTTP calls |
| `--retries` | integer | `2` | Retries per item for transient errors (`0` to `5`) |
| `--limit` | integer | none | Maximum candidate items attempted in this run (`1` to `100000`) |
| `--max-consecutive-failures` | integer | `5` | Consecutive service failures before early stop (`1` to `100`) |
| `--recovery-wait` | duration | `30s` | First pause after a service failure; doubles up to 5 minutes |
| `--item-attempts` | integer | `5` | Attempts per item in one run (`1` to `10`) |
| `--timeout` | duration | none | Optional overall wall-clock deadline for the batch |
| `--eagle-url` | string | `http://127.0.0.1:41595` | Eagle 4 base URL |
| `--lm-url` | string | `http://127.0.0.1:1234` | LM Studio base URL |

## Codes

| Code | Exit | When |
|---|---|---|
| `EAGLE_UNREACHABLE` | 78 | Eagle 4 Local Web API v2 cannot be reached or rejects authentication |
| `EAGLE_LM_UNREACHABLE` | 78 | LM Studio Local REST API v1 cannot be reached or rejects authentication |
| `EAGLE_FOLDER_NOT_FOUND` | 2 | `--folder` matches no folder in the active Eagle library |
| `EAGLE_FOLDER_AMBIGUOUS` | 2 | `--folder` matches several folder names; use a full slash path or ID |
| `EAGLE_MODEL_NOT_FOUND` | 2 | `--model` is not reported by LM Studio `GET /api/v1/models` |
| `EAGLE_MODEL_NO_VISION` | 2 | The selected LM Studio model does not advertise vision capability |
| `EAGLE_REASONING_UNSUPPORTED` | 2 | The selected model rejects the requested `--reasoning` level |
| `EAGLE_PROMPT_INVALID` | 2 | `--prompt-file` cannot be read, is not a regular file, or is empty |
| `EAGLE_PARTIAL_FAILURE` | 1 | One or more items failed during `describe`; partial counts remain in data |
