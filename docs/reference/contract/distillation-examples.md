# Distillation record examples

These offline examples preserve qpdf's historical 67 eligible jobs, including its 11 internal jobs.
The [record contract](distillation-records.md) owns the fields and completion rules.
The historical source supplies identities, never current execution proof.

## Materialize full and restricted records

Run this block from the repository root with an absolute, disposable output directory.
It reads the committed qpdf snapshot from `9d7817a0` without invoking qpdf or a network service.
The restricted request selects page extraction and its password-file dependency.
Other eligible jobs remain `missing` outside the restricted wave.
Both selections preserve the original human words and selected internal jobs.

```sh
uv run --no-project --python 3.12 python - /absolute/disposable/examples <<'PY'
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tomllib

root = Path(sys.argv[1])
root.mkdir(parents=True, exist_ok=False)
revision = subprocess.check_output(
    ["git", "rev-parse", "9d7817a0"], text=True
).strip()
source = subprocess.check_output(
    ["git", "show", f"{revision}:providers/qpdf/progress.toml"]
)
legacy = tomllib.loads(source.decode())
eligible = [j["id"] for j in legacy["jobs"] if j["status"] != "out-of-scope"]
assert len(eligible) == 67

def digest(data):
    return hashlib.sha256(data).hexdigest()

def fields(values):
    return "".join(f"{key} = {json.dumps(value)}\n" for key, value in values.items())

def table(name, values):
    return f"\n[[{name}]]\n" + fields(values)

versions = {"format_version": 1, "contract_version": 1}
inventory = fields(versions)
inventory += "\n[tool]\n" + fields({
    "requested": "qpdf", "executable": "qpdf",
    "public_name": "qpdf", "version": "12.4.2",
})
inventory += table("sources", {
    "id": "historical-progress", "kind": "docs", "revision": revision,
    "sha256": digest(source), "location": "source-progress.toml",
    "items": [job["id"] for job in legacy["jobs"]],
})
for job in legacy["jobs"]:
    item = {"id": job["id"], "class": job.get("class", "command"),
            "depends_on": ["tuning-password-file"] if job["id"] == "page-select" else []}
    if job["status"] == "out-of-scope":
        item["reason"] = job["reason"]
        if "quote" in job:
            item["quote"] = job["quote"]
    inventory += table("jobs", item)
for job in legacy["jobs"]:
    target = "exclusion" if job["status"] == "out-of-scope" else job["class"]
    inventory += table("coverage", {
        "id": job["id"], "source_id": "historical-progress", "kind": "operation",
        "source": job["source"], "flags": job.get("flags", []),
        "target": "result" if target == "command" else target, "job": job["id"],
    })
inventory = inventory.encode()
requests = {
    "full": ("all", eligible),
    "restricted": ("Extract pages with a password file", ["page-select", "tuning-password-file"]),
}
for name, (request, selected) in requests.items():
    folder = root / name
    folder.mkdir()
    (folder / "source-progress.toml").write_bytes(source)
    (folder / "inventory.toml").write_bytes(inventory)
    selection = fields({**versions, "inventory_sha256": digest(inventory), "request": request})
    selection += table("waves", {"id": 1, "chosen": request, "selected": selected})
    selection = selection.encode()
    (folder / "selection.toml").write_bytes(selection)
    progress = fields({**versions, "skill": legacy["skill"],
                       "selection_sha256": digest(selection)})
    for old in legacy["jobs"]:
        job = dict(old)
        if job["status"] != "out-of-scope":
            job["status"] = "missing"
            for key in ("command", "wave", "owner", "tool_version", "evidence"):
                job.pop(key, None)
            if job["id"] in selected:
                job["wave"] = 1
        progress += table("jobs", job)
    (folder / "progress.toml").write_text(progress)
    for path in folder.glob("*.toml"):
        tomllib.loads(path.read_text())
    print(name, "expected", len(selected), "tested", 0, "selection", digest(selection))
PY
```

The output reports 67 expected jobs for `full`, and two for `restricted`.
Neither record is complete: every eligible progress row remains `missing`.
Both select `tuning-password-file`, with its own required evidence.
The full selection also retains every other internal job from the historical snapshot.
This fixture demonstrates selection, not a fresh inventory of the current qpdf manual.

## Preserve versions and scope

A prose edit to this page leaves both version integers equal to 1.
It changes no generated record when the block remains unchanged.
The selection digest stays separate from the mutable job statuses.
The human's initiating decision retains that digest, as the contract requires.

Removing `selection.toml` prevents completion, even if progress claims every job passed.
Removing `tuning-password-file` from progress leaves the expected full count at 67.
Testing the remaining 66 jobs cannot compensate for that missing internal job.
Changing a selected ID without a linked, approved replacement prevents completion.
An author cannot approve that change by recomputing `selection_sha256` in progress.
These are contract walkthroughs. The offline checker implements their enforcement in subsequent cards.
