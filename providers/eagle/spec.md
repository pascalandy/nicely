# Eagle provider

This page defines `ncly eagle describe`, which annotates unannotated Eagle items with a local LM Studio vision model.

## Command

```sh
ncly eagle describe --folder NAME --tag NAME [--include-descendants] [--replace] [--eagle-url URL] [--lmstudio-url URL] [--model ID] [--prompt TEXT | --prompt-file FILE] [--timeout DURATION] [--run-id ID] [--dry-run] [--json]
```

The command resolves `NAME` through Eagle V2 `GET /folder/get?limit=1000`. Zero or multiple matches fail. Descendants are included only with `--include-descendants`. Items are paginated through `POST /item/get`.

Before writes, the command reports the resolved folder, descendant choice, replacement choice, and counts. Existing annotations are never overwritten unless `--replace` is set. Tagged items are always skipped. Existing tags are preserved.

For each item, LM Studio receives `POST /chat/completions` with a text prompt and an image URL data URI. `filePath` and `fileURL` are accepted first, with `thumbnailURL` and `url` fallbacks. The command reads local files and base64 encodes them. Requests run sequentially. The batch timeout defaults to 24 hours.

The command re-reads each item immediately before `POST /item/update` and sends `{id, annotation, tags}` together. It reads the item back and verifies the exact annotation and requested tag. Eagle replaces the full tags list and documents no conditional update, so a concurrent editor can still race this read and update. An uncertain update is settled by read-back; otherwise the run returns `EAGLE_RESUME_UNSAFE`.

Records contain `infer` and `annotate` steps per candidate. Inference failures are failed and resumable. Annotation uncertainty is unknown and requires read-back before resume. Inference evidence stores generated text and model and prompt fingerprints only.

Official references: [Eagle Web API V2](https://developer.eagle.cool/web-api) and [LM Studio Chat Completions](https://lmstudio.ai/docs/developer/openai-compat/chat-completions).
