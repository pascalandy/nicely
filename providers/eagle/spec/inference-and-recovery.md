# Prompt, inference, and recovery

These rules of [`ncly eagle describe`](../spec.md#ncly-eagle-describe) cover the model call, retries, outages, and stops.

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
  All attempts share one budget of inference requests: the larger of `--item-attempts` and `--retries` plus one.
  Before it repeats a request, `describe` reads the model settings again, because LM Studio may have restarted.
  A description that was generated but not saved is reused, without a new inference.
  An unreadable local image is not tried again. A pass that settles no item, with more failed items than `--max-consecutive-failures`, ends the attempts, because a setting is the likely cause.
- A run that stops early reports `stop_reason`: `deadline`, `service_failures`, or `library_changed`.
  `stop_detail` gives the last error of the service that did not come back.
- `--limit` caps candidate items attempted per run for pilot runs.
- The tag in Eagle is the only record of progress.
  A crash or a restart of the machine therefore loses at most the item in flight.
- `SIGINT` or `SIGTERM` stops cleanly after aborting the in-flight request; rerunning the same command resumes from untagged items.
- `--dry-run` resolves the folder, inspects LM Studio capabilities, counts every disposition, and performs zero inference or writes.
