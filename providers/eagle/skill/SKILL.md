---
name: eagle
description: Describe unannotated items in Eagle with a local LM Studio model.
---

# Eagle

Use Eagle 4.0 Build 21 or later with its Web API V2 enabled. Run LM Studio's OpenAI-compatible server with a vision model loaded.

## Describe a folder

1. Preview the exact folder and tag selection:

   ```sh
   ncly eagle describe --folder "Folder name" --tag "described" --dry-run --json
   ```

2. Run with an explicit ID so a later call can resume:

   ```sh
   ncly eagle describe --folder "Folder name" --tag "described" --run-id batch-1 --json
   ```

3. Add `--include-descendants` only when child folders belong in the batch.
4. Add `--replace` only when existing untagged descriptions may be replaced.
5. Give either `--prompt` or `--prompt-file` for a custom instruction.
6. Read `run_id`, `counts`, and each item status from the JSON answer.
7. Resume an interrupted run with the same selection and `--run-id`.

The command skips items that already have the tag. It leaves existing annotations without the tag untouched unless `--replace` is set. It preserves current tags when adding the requested tag.

Eagle replaces the full tag list on item update. The command re-reads tags immediately before its update and writes annotation and tags together. Eagle documents no conditional update, so another editor can still change the item between that read and update.

`--eagle-url` defaults to `http://localhost:41595/api/v2`. `--lmstudio-url` defaults to `http://localhost:1234/v1`. `--model` defaults to `qwen/qwen4-35b-a3b`.

See the [Eagle Web API V2](https://developer.eagle.cool/web-api) and [LM Studio Chat Completions](https://lmstudio.ai/docs/developer/openai-compat/chat-completions) documentation.
