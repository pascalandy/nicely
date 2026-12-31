---
name: eagle
description: List Eagle 4 folders and generate resumable image descriptions via LM Studio.
---

# eagle

`ncly eagle` automates Eagle 4 library descriptions through Eagle's local Web API v2 and LM Studio's local REST API v1.
Both services run locally without API keys by default; optional tokens come from `EAGLE_API_TOKEN` and `LM_STUDIO_API_TOKEN`.

- Use `ncly eagle status --live --json` to verify Eagle 4 and LM Studio before a batch
- Use `ncly eagle folders --json` to find exact folder IDs, full slash paths, and duplicate folder names
- Use `ncly eagle describe --folder <path-or-id> --tag <tag> --model <model> --dry-run --json` before any write
- Pass `--include-subfolders` explicitly when descendant subfolders should be included
- Existing descriptions without the tag stay untouched by default and appear in `counts.already_described`
- Pass `--replace-existing --force` only when you want to overwrite untagged existing descriptions; tagged items are always skipped
- Supply custom description instructions with `--prompt <text>` or `--prompt-file <path>`
- Keep `--reasoning off` (default) and sequential execution for fast, stable bulk captioning; test a pilot with `--limit 30`
- Leave a long run alone during an outage, because it waits for Eagle and LM Studio and tries failed items again
- Expect a run to stop after 5 consecutive service failures
- When `stopped_early` is true, read `stop_reason` and `stop_detail`, fix that cause, then rerun
- Start one run at a time, and do not edit the same items in Eagle during a run
- Rerun the exact same command to resume after any interruption or failure; tagged items are skipped automatically
