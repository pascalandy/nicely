# eagle provider spec

`eagle` is a first-party external provider, built as `ncly-eagle` from this folder.
It lists Eagle 4 folders and generates resumable image descriptions through LM Studio.
It follows the [contract](../../docs/reference/contract.md).

## Scope and boundaries

`eagle` talks to two local HTTP services over loopback by default:

- Eagle 4 Local Web API v2 at `http://127.0.0.1:41595/api/v2`
- LM Studio Local REST API v1 at `http://127.0.0.1:1234/api/v1`

Neither service requires a key on localhost.
Optional tokens come only from environment variables (`EAGLE_API_TOKEN` and `LM_STUDIO_API_TOKEN`), never from CLI flags or logs.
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
- `--replace-existing` is an explicit opt-in switch that replaces existing descriptions on untagged items without keeping a local backup.
- Immediately before writing an item, `describe` re-reads it via `POST /api/v2/item/get` with `{"id": "<id>"}`.
  If `annotation` changed since scanning, or became non-empty in default mode, the item is counted as `concurrent_edit` and stays untouched.
- `describe` merges `--tag` into the fresh `tags` array and writes `annotation` and `tags` in one `POST /api/v2/item/update` call.
  Every existing tag is preserved, and no other tag is added.
- Failed, skipped, deleted, unsupported, or interrupted items are never tagged.

### Prompt, inference, and resilience

- Pass the description instruction through `--prompt <text>` or `--prompt-file <path>` (mutually exclusive).
  When neither is set, `describe` uses a concise factual default prompt.
- Pre-flight calls `GET /api/v1/models` to verify model presence, vision capability, and supported `--reasoning` option.
- Inference runs strictly one image at a time against `POST /api/v1/chat` with `store: false` and `--reasoning` (default `off`).
- Decoded JPEG, PNG, and GIF images exceeding `--max-image-dim` (default 1024 px) are downscaled to JPEG before encoding.
- Non-stdlib formats (such as HEIC, RAW, PSD, TIFF, SVG) fall back to Eagle's local thumbnail preview in `auto` mode.
- Stray `<think>...</think>` blocks are stripped defensively; unclosed reasoning blocks or empty results fail the item without writing.
- Each request uses `--request-timeout` (default `120s`) and retries transient HTTP/network failures up to `--retries` times (default `2`).
- `--max-consecutive-failures` (default `5`) stops a run early when the inference server becomes unavailable, preserving all completed work.
- `--limit` caps candidate items processed per run for pilot runs.
- `SIGINT` or `SIGTERM` stops cleanly after aborting the in-flight request; rerunning the same command resumes from untagged items.
- `--dry-run` resolves the folder, inspects LM Studio capabilities, counts every disposition, and performs zero inference or writes.

### Flags

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `--folder` | string | required | Eagle folder ID, slash path, or unique name |
| `--tag` | string | required | Marker tag added after each successful update |
| `--model` | string | required | LM Studio model key |
| `--include-subfolders` | boolean | `false` | Include items from descendant subfolders |
| `--replace-existing` | boolean | `false` | Opt-in replacement of existing descriptions on untagged items |
| `--prompt` | string | built-in | System prompt text sent to the vision model |
| `--prompt-file` | string | none | Regular UTF-8 file containing the system prompt |
| `--reasoning` | string | `off` | Reasoning effort: `off`, `low`, `medium`, `high`, `xhigh`, `on` |
| `--max-tokens` | integer | `512` | Maximum output tokens per image (`32` to `16384`) |
| `--temperature` | number | `0.2` | Sampling temperature (`0` to `1`) |
| `--max-image-dim` | integer | `1024` | Maximum image edge in pixels (`256` to `4096`) |
| `--image-source` | string | `auto` | Image selection mode: `auto`, `original`, `thumbnail` |
| `--request-timeout` | duration | `120s` | Per-request LM Studio timeout |
| `--retries` | integer | `2` | Retries per item for transient errors (`0` to `5`) |
| `--limit` | integer | none | Maximum candidate items processed in this run (`1` to `100000`) |
| `--max-consecutive-failures` | integer | `5` | Consecutive failures before early stop (`1` to `100`) |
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
