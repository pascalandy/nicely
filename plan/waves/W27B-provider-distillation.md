---
id: W27B
project: NCLY
status: done
active: false
label: wave:W27B
skill_version: "4.6.0"
executor: agent
created_with: "4.6.0"
validated_with: "5.0.0"
validation_sha256: "e718bf77cc1e31f8f93d183bb7ecc72b4929729c51a2f1022b4ef81ca394aacf"
---

# W27B: provider-distillation

## Goal

Un agent peut créer ou reprendre un provider officiel, connaître la prochaine action et prouver que chaque job demandé fonctionne avec le vrai CLI.

Le [dossier de conception](../provider-distillation.md) conserve les constats, les transitions, les contrats et les exemples. Le [protocole de QA](../qa.md#provider-distillation) fixe les témoins et la mesure.

## Exit criteria

- [x] **SC7 · FR-17** Le contrôle hors ligne valide les sept registres migrés. Il refuse une vague en double, un type invalide et la perte d'un job demandé, même interne. Le cas qpdf de [D006](../decisions.md#d006-insert-w27b-before-expanding-the-provider-catalog) signale le job manquant sur 67 (QA acceptée : `E09-QA2` `#648`)
- [x] **SC8 · FR-18** Deux tentatives simultanées du même outil vérifient chacune leur binaire et nettoient leur seule cible. Aucun essai ne modifie l'installation courante ou ne dépasse les permissions accordées (QA acceptée : `E10-QA2` `#651`)
- [x] **SC9 · FR-19** Le verdict calculé `ready` exige une preuve valide pour chaque job choisi et chaque vague antérieure, une cible propre et une revue indépendante favorable sur la révision courante. Les tests de transitions couvrent le [budget de revue](../decisions.md#d007-bound-the-review-of-one-distillation-attempt). La publication exige un accord distinct (QA acceptée : `E11-QA2` `#660`)
- [ ] **SC10 · FR-20** *(dispense PM [D011](../decisions.md#d011-close-w27b-and-pivot-to-sdk-plumbing-and-three-verb-distillation))* `E12-T01` à `E12-T07` livrés ; `E12-T08` (`#667`) et `E12-QA2` (`#668`) sont remplacés par l'unification du skill et le passage à `start|status|verify`
- [ ] **SC11 · NFR-06** *(retiré par [D011](../decisions.md#d011-close-w27b-and-pivot-to-sdk-plumbing-and-three-verb-distillation))* Le banc synthétique de 15 essais Haiku/Terra (`D010`, `E13-T05` `#669`, `E13-QA2` `#670`) est abandonné au profit d'une refonte `sdk/` et d'observations sur de vraies PR dans `nicely-research`

## Epics

### E09: Detect a missing job against the original request → #629

- Traces: [Design](../provider-distillation.md#selection), [QA](../qa.md#provider-distillation), SC7, FR-17
- Executor: agent
- Problem (CMO): The queries count editable rows. Dropping a job can leave a perfect score.
- Outcome (FMO): An offline check compares the original selection with every job. Its diagnostics name invalid fields, exclusions and missing work.
- Full check: After independent final QA, the E09-T05 implementer runs `uv run --no-project --python 3.12 just check-full --keep-going`. Record exit 0, the candidate SHA and tree, and successful full CI on that SHA. Apply [epic closure](../../docs/north-star/rules/verification.md#close-an-epic).

#### E09-T01: Define the versioned inventory and selection records → #634

- Kind: chore · Executor: agent · State: done
- Today: The record stores a skill commit and mutable job rows. It has no separate set of expected IDs.
- After: A documented format separates source facts, user choices and mutable progress.
- Traces: [Design](../provider-distillation.md#selection), [QA](../qa.md#provider-distillation), SC7, FR-17
- Contract: Versioned TOML for tool identity, source revision, coverage links, explicit exclusions and selected IDs.
- Acceptance:
  - [ ] Read the full and restricted qpdf examples. Both retain the original request and selected internal jobs.
  - [ ] Compare the examples after a prose edit. Their contract version stays equal.
  - [ ] Verify that absent selections and changes without user approval prevent completion.
- Verify: `uv run --no-project --python 3.12 just test-docs` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Provider runtime changes and live network calls.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E09-T01",
  "blocked_by": [],
  "needs": [],
  "touches": [
    "docs/north-star/contract/distillation-records.md",
    "docs/north-star/contract.md",
    "providers/skill/nicely-provider/progress.md"
  ]
}
```

#### E09-T02: Validate TOML types, job fields and gap names → #636

- Kind: feature · Executor: agent · State: done
- Today: The manual queries accept a numeric owner and an invalid job ID. They omit the out-of-credit gap.
- After: Each diagnostic identifies the file, field and job. Valid incomplete records remain readable.
- Traces: [Design](../provider-distillation.md#selection), [QA](../qa.md#provider-distillation), SC7, FR-17
- Contract: Use the field types and status requirements from E09-T01.
- Acceptance:
  - [ ] Reject an unknown key, an uppercase job ID, a numeric owner and a duplicate wave ID separately.
  - [ ] Reject a missing command on a tested command row and a blocked row without a cause.
  - [ ] Accept a justified out-of-credit block. Reject an invented gap and an interactive prompt marked as tested.
  - [ ] Accept a valid missing row outside a wave and all five documented statuses.
- Verify: `go -C tools test -count=1 ./cmd/distill/records/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Provider runtime changes and live network calls.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E09-T02",
  "blocked_by": [
    {
      "id": "E09-T01",
      "why": "contract for record fields"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/records/**",
    "providers/skill/nicely-provider/review/jobs.md"
  ]
}
```

#### E09-QA1: QA: Reject malformed records → #641

- Kind: qa · Executor: QA agent on the QA machine · State: done · Verdict: accepted
- Procedure: Read `$HOME/.claude/skills/rolling-wave-planning/references/qa-task.md` and follow every applicable step.
- Context: The queries count editable rows. Dropping a job can leave a perfect score. An offline check compares the original selection with every job. Its diagnostics name invalid fields, exclusions and missing work.
- Traces: [Design](../provider-distillation.md#selection), [QA](../qa.md#provider-distillation), SC7, FR-17
- QA scenarios (≤ 8):
  - [ ] FR-17: Read both selection examples. A numeric owner fails with the exact field name.
  - [ ] FR-17: Replace an invalid gap with out-of-credit and its cause. Accept the block without granting completion.
- Intermediate QA: Test the first 2 tasks together on the default branch. Report the tested SHA and tree.
- Output after the QA issue is ready: Report each scenario and finding on the QA issue. Apply the verdict label. File one issue per finding. Relay Scope, Verdict and Next to the PM. Include the gallery, screenshots and guided videos for visible journeys. For nonvisual cases, state why no visual evidence applies.
- Record owner: The local record implementer on om1 imports `qa.json` from `$HOME/projects/.qa-evidence/nicely/<run>/` into `docs/qa/<run>.json`. That implementer owns the record checks and delivery. QA makes no commit or PR.
- Evidence handoff: The Coordinator copies the run folder from mini to the same relative path on om1 with `scp -r`. Verify the record and transcripts there. Follow the [evidence recipe](../qa.md#distillation-evidence).
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E09-QA1",
  "verifies": [
    "E09-T01",
    "E09-T02"
  ],
  "needs": []
}
```

#### E09-T03: Map source examples to jobs, variants and parameters → #637

- Kind: feature · Executor: agent · State: done
- Today: Three qpdf inventories cover 140 options but count 129, 133 and 67 tested jobs.
- After: Each source example and flag maps to a result, variant, parameter, internal use or justified exclusion.
- Traces: [Design](../provider-distillation.md#selection), [QA](../qa.md#provider-distillation), SC7, FR-17
- Contract: Use the source and tool identities from E09-T01.
- Acceptance:
  - [ ] Classify the accessibility option as an encryption parameter. Require a distinct assertion for its effect.
  - [ ] Remove one example while keeping its flags elsewhere. Report the missing example.
  - [ ] Resolve ImageMagick to magick with public name imagemagick. Reject ambiguous aliases before writing.
  - [ ] Keep rg distinct from ripgrep-all. Detect duplicate pairs of source and ordered flags.
- Verify: `go -C tools test -count=1 ./cmd/distill/inventory/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Provider runtime changes and live network calls.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E09-T03",
  "blocked_by": [
    {
      "id": "E09-T01",
      "why": "contract for source identity and coverage links"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/inventory/**"
  ]
}
```

#### E09-T04: Freeze both full and partial job selections → #642

- Kind: feature · Executor: agent · State: done
- Today: The wave query in review/jobs.md counts only rows with a wave number.
- After: The expected IDs survive removal, substitution and reassignment of progress rows.
- Traces: [Design](../provider-distillation.md#selection), [QA](../qa.md#provider-distillation), SC7, FR-17
- Contract: Freeze source and selection fingerprints before implementation. Count distinct matching IDs.
- Acceptance:
  - [ ] Run inventory from the QA playbook. Report tuning-password-file and 66 of 67 after removal.
  - [ ] Run subset. Accept 2 of 2 with unselected rows. Report inspect-page-count and 1 of 2 after removal.
  - [ ] Substitute an extra tested ID for the missing one. Keep the score at 1 of 2.
  - [ ] Refuse an empty selection, a changed fingerprint and an unsupported exclusion. Preserve the previous choice.
- Verify: `go -C tools test -count=1 ./cmd/distill/selection/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Provider runtime changes and live network calls.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E09-T04",
  "blocked_by": [
    {
      "id": "E09-T02",
      "why": "needs validated rows"
    },
    {
      "id": "E09-T03",
      "why": "needs the independent inventory"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/selection/**"
  ]
}
```

#### E09-T05: Expose the offline check in both verification tiers → #645

- Kind: feature · Executor: agent · State: done
- Today: The repository limits exempt progress records. No executable check validates their meaning.
- After: Affected checks include changed records. Full verification covers every provider, including supported legacy inputs.
- Traces: [Design](../provider-distillation.md#selection), [QA](../qa.md#provider-distillation), SC7, FR-17
- Contract: The repository recipe `just distill check <tool>` returns field diagnostics and a nonzero exit for invalid data.
- Acceptance:
  - [ ] Check the seven providers. Identify legacy inputs that lack a current proof.
  - [ ] Change only a progress record in a fixture. Both affected and full verification reject an invalid owner.
  - [ ] Run offline without a test target. A valid unfinished record passes validation and remains unfinished.
  - [ ] Request an unknown tool. Its check fails without modifying the user's installation.
- Verify: `go -C tools test -count=1 ./cmd/distill/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Provider runtime changes and live network calls.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E09-T05",
  "blocked_by": [
    {
      "id": "E09-T04",
      "why": "needs the selection comparison"
    }
  ],
  "needs": [],
  "touches": [
    "justfile",
    "tools/cmd/distill/main.go",
    "tools/cmd/distill/check.go",
    "tools/cmd/distill/check_test.go",
    "tools/cmd/check/**"
  ]
}
```

#### E09-QA2: QA: Detect a missing job against the original request → #648

- Kind: qa · Executor: QA agent on the QA machine · State: done · Verdict: accepted
- Procedure: Read `$HOME/.claude/skills/rolling-wave-planning/references/qa-task.md` and follow every applicable step.
- Context: The queries count editable rows. Dropping a job can leave a perfect score. An offline check compares the original selection with every job. Its diagnostics name invalid fields, exclusions and missing work.
- Traces: [Design](../provider-distillation.md#selection), [QA](../qa.md#provider-distillation), SC7, FR-17
- QA scenarios (≤ 8):
  - [ ] FR-17: Run inventory and subset. Compare the missing IDs with each original selection.
  - [ ] FR-17: Remove an example while retaining every option. The inventory reports that example.
  - [ ] FR-17: Change the owner type. Check offline rejection through the recipe and the repository check.
  - [ ] FR-17: Check all seven legacy inputs offline. No unproven result becomes ready.
- Final epic QA: Test the combined E09 candidate before merge. Check every task acceptance item and targeted Verify command. Send the verdict and evidence to the E09-T05 implementer via the Coordinator. Repeat after each fix. Publish only when the issue is ready and the tested tree matches.
- Output after the QA issue is ready: Report each scenario and finding on the QA issue. Apply the verdict label. File one issue per finding. Relay Scope, Verdict and Next to the PM. Include the gallery, screenshots and guided videos for visible journeys. For nonvisual cases, state why no visual evidence applies.
- Record owner: The local record implementer on om1 imports `qa.json` from `$HOME/projects/.qa-evidence/nicely/<run>/` into `docs/qa/<run>.json`. That implementer owns the record checks and delivery. QA makes no commit or PR.
- Evidence handoff: The Coordinator copies the run folder from mini to the same relative path on om1 with `scp -r`. Verify the record and transcripts there. Follow the [evidence recipe](../qa.md#distillation-evidence).
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E09-QA2",
  "verifies": [
    "E09-T01",
    "E09-T02",
    "E09-T03",
    "E09-T04",
    "E09-T05"
  ],
  "needs": []
}
```

### E10: Keep concurrent attempts and user permissions separate → #630

- Traces: [Design](../provider-distillation.md#author-journey), [QA](../qa.md#provider-distillation), SC8, FR-18
- Executor: agent
- Problem (CMO): Two worktrees can install the same binary in a shared folder. A prefix sweep can remove another attempt's files.
- Outcome (FMO): Each attempt verifies its own binary in disposable storage. Unapproved effects stop before they occur.
- Full check: After independent final QA, the E10-T04 implementer runs `uv run --no-project --python 3.12 just check-full --keep-going`. Record exit 0, the candidate SHA and tree, and successful full CI on that SHA. Apply [epic closure](../../docs/north-star/rules/verification.md#close-an-epic).

#### E10-T01: Specify attempt identity and independent permissions → #635

- Kind: chore · Executor: agent · State: done
- Today: The prompt combines dependency installation with production reads. The default installation uses shared paths.
- After: One attempt owns its workspace, binaries, target and grants.
- Traces: [Design](../provider-distillation.md#author-journey), [QA](../qa.md#provider-distillation), SC8, FR-18
- Contract: A stable attempt ID binds the workspace, tool and selection. Four independent grants default to denied.
- Acceptance:
  - [ ] Read the permission table for no consent, installation only and production reads only. Each action has one outcome.
  - [ ] Verify that permanent installation and publication each require a separate grant.
  - [ ] Compare a restart and a parallel attempt. Only the restart retains the original identity.
  - [ ] Check that a key grant, interactive login and sudo stay with the human.
- Verify: `uv run --no-project --python 3.12 just test-docs` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Permanent installs, key grants and production writes.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E10-T01",
  "blocked_by": [],
  "needs": [],
  "touches": [
    "docs/north-star/contract/distillation-attempts.md"
  ]
}
```

#### E10-T02: Build the provider in an owned scratch environment → #638

- Kind: feature · Executor: agent · State: done
- Today: scripts/install.sh uses shared XDG defaults. Live tests resolve ncly from PATH.
- After: Each attempt owns its PATH, XDG folders, target and build. Cleanup preserves sibling targets.
- Traces: [Design](../provider-distillation.md#author-journey), [QA](../qa.md#provider-distillation), SC8, FR-18
- Contract: Use E10-T01 ownership rules and the SDK owned-run contract.
- Acceptance:
  - [ ] Launch two builds of one provider. Verify different binary paths and fingerprints.
  - [ ] Swap either the executable or its manifest. Reject the mismatch before starting a job.
  - [ ] Keep a sibling folder with the same prefix intact through normal and interrupted cleanup.
  - [ ] Compare fingerprints of the regular installation before and after both runs. They match.
- Verify: `go -C tools test -count=1 ./cmd/distill/workspace/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Permanent installs, key grants and production writes.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E10-T02",
  "blocked_by": [
    {
      "id": "E10-T01",
      "why": "contract for attempt ownership"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/workspace/**"
  ]
}
```

#### E10-QA1: QA: Isolate competing builds → #643

- Kind: qa · Executor: QA agent on the QA machine · State: done · Verdict: accepted
- Procedure: Read `$HOME/.claude/skills/rolling-wave-planning/references/qa-task.md` and follow every applicable step.
- Context: Two worktrees can install the same binary in a shared folder. A prefix sweep can remove another attempt's files. Each attempt verifies its own binary in disposable storage. Unapproved effects stop before they occur.
- Traces: [Design](../provider-distillation.md#author-journey), [QA](../qa.md#provider-distillation), SC8, FR-18
- QA scenarios (≤ 8):
  - [ ] FR-18: Start two builds with distinct fingerprints. Cross their manifests. Confirm rejection of both mismatches.
  - [ ] FR-18: Interrupt one copy. Check the other target and user folders byte for byte.
- Intermediate QA: Test the first 2 tasks together on the default branch. Report the tested SHA and tree.
- Output after the QA issue is ready: Report each scenario and finding on the QA issue. Apply the verdict label. File one issue per finding. Relay Scope, Verdict and Next to the PM. Include the gallery, screenshots and guided videos for visible journeys. For nonvisual cases, state why no visual evidence applies.
- Record owner: The local record implementer on om1 imports `qa.json` from `$HOME/projects/.qa-evidence/nicely/<run>/` into `docs/qa/<run>.json`. That implementer owns the record checks and delivery. QA makes no commit or PR.
- Evidence handoff: The Coordinator copies the run folder from mini to the same relative path on om1 with `scp -r`. Verify the record and transcripts there. Follow the [evidence recipe](../qa.md#distillation-evidence).
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E10-QA1",
  "verifies": [
    "E10-T01",
    "E10-T02"
  ],
  "needs": []
}
```

#### E10-T03: Check access and QA prerequisites before effects → #639

- Kind: feature · Executor: agent · State: done
- Today: A missing Whisper model stops a test after doctor succeeds. An X display can already be active.
- After: The attempt distinguishes user prerequisites from fixtures. Effective grants limit external actions.
- Traces: [Design](../provider-distillation.md#author-journey), [QA](../qa.md#provider-distillation), SC8, FR-18
- Contract: Use the four grants from E10-T01. Name the obstacle and the actor who can clear it.
- Acceptance:
  - [ ] Run the three consent cases. Count calls at a local endpoint and writes to a scratch destination.
  - [ ] Remove the model fixture. Report its absence without a download or a successful test.
  - [ ] Occupy the preferred display in a controlled fixture. The negative test still uses a verified unavailable target.
  - [ ] Remove a required program. Show its fix without installing it when consent is absent.
- Verify: `go -C tools test -count=1 ./cmd/distill/access/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Permanent installs, key grants and production writes.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E10-T03",
  "blocked_by": [
    {
      "id": "E10-T01",
      "why": "contract for permissions and targets"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/access/**"
  ]
}
```

#### E10-T04: Start or resume exactly one isolated attempt → #649

- Kind: feature · Executor: agent · State: done
- Today: The prompt checks origin/main for an existing provider. A restart does not identify which work to keep.
- After: Creation detects collisions. A restart keeps only the selected attempt's state and permissions.
- Traces: [Design](../provider-distillation.md#author-journey), [QA](../qa.md#provider-distillation), SC8, FR-18
- Contract: `just distill init <tool>` resolves one tool and creates or resumes a named attempt with an explicit mode.
- Acceptance:
  - [ ] Start a new attempt for an absent tool. The regular installation stays unchanged.
  - [ ] Request new qpdf work on a checkout containing qpdf. Refuse creation before any mutation.
  - [ ] Repeat init for the same attempt. Preserve its target and selection. Reject a conflicting ID or wrong tool.
  - [ ] Remove access from one job. Other independent work can continue without a prompt.
- Verify: `go -C tools test -count=1 ./cmd/distill/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Permanent installs, key grants and production writes.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E10-T04",
  "blocked_by": [
    {
      "id": "E10-T02",
      "why": "needs verified workspace paths"
    },
    {
      "id": "E10-T03",
      "why": "needs the permission check"
    },
    {
      "id": "E09-T05",
      "why": "shared path tools/cmd/distill/main.go and checked selection"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/main.go",
    "tools/cmd/distill/init.go",
    "tools/cmd/distill/init_test.go"
  ]
}
```

#### E10-QA2: QA: Keep concurrent attempts and user permissions separate → #651

- Kind: qa · Executor: QA agent on the QA machine · State: done · Verdict: accepted
- Procedure: Read `$HOME/.claude/skills/rolling-wave-planning/references/qa-task.md` and follow every applicable step.
- Context: Two worktrees can install the same binary in a shared folder. A prefix sweep can remove another attempt's files. Each attempt verifies its own binary in disposable storage. Unapproved effects stop before they occur.
- Traces: [Design](../provider-distillation.md#author-journey), [QA](../qa.md#provider-distillation), SC8, FR-18
- QA scenarios (≤ 8):
  - [ ] FR-18: Run isolate and consent together. No default user path changes under any grant combination.
  - [ ] FR-18: Run init twice on one attempt. Preserve the target. A different tool cannot reuse that ID.
  - [ ] FR-18: Remove a model fixture with the CLI present. Check that the report separates those requirements.
  - [ ] FR-18: Try to create an existing provider. Its directory and registered commands remain unchanged.
- Final epic QA: Test the combined E10 candidate before merge. Check every task acceptance item and targeted Verify command. Send the verdict and evidence to the E10-T04 implementer via the Coordinator. Repeat after each fix. Publish only when the issue is ready and the tested tree matches.
- Output after the QA issue is ready: Report each scenario and finding on the QA issue. Apply the verdict label. File one issue per finding. Relay Scope, Verdict and Next to the PM. Include the gallery, screenshots and guided videos for visible journeys. For nonvisual cases, state why no visual evidence applies.
- Record owner: The local record implementer on om1 imports `qa.json` from `$HOME/projects/.qa-evidence/nicely/<run>/` into `docs/qa/<run>.json`. That implementer owns the record checks and delivery. QA makes no commit or PR.
- Evidence handoff: The Coordinator copies the run folder from mini to the same relative path on om1 with `scp -r`. Verify the record and transcripts there. Follow the [evidence recipe](../qa.md#distillation-evidence).
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E10-QA2",
  "verifies": [
    "E10-T01",
    "E10-T02",
    "E10-T03",
    "E10-T04"
  ],
  "needs": []
}
```

### E11: Refuse completion without current independent evidence → #631

- Traces: [Design](../provider-distillation.md#state-model), [QA](../qa.md#provider-distillation), SC9, FR-19
- Executor: agent
- Problem (CMO): A tested row can point to an empty line. A clean review can precede a later edit.
- Outcome (FMO): The final verdict checks the selected jobs, previous waves, current candidate, clean target and review budget.
- Full check: After independent final QA, the E11-T05 implementer runs `uv run --no-project --python 3.12 just check-full --keep-going`. Record exit 0, the candidate SHA and tree, and successful full CI on that SHA. Apply [epic closure](../../docs/north-star/rules/verification.md#close-an-epic).

#### E11-T01: Define evidence, review events and valid transitions → #640

- Kind: chore · Executor: agent · State: done
- Today: Line numbers drift. The provider template's finish gate reads different records from those of official providers.
- After: The contract identifies each assertion, its inputs and its result. It lists every permitted transition and refusal.
- Traces: [Design](../provider-distillation.md#state-model), [QA](../qa.md#provider-distillation), SC9, FR-19
- Contract: A receipt binds an attempt, selection, revision, binary, sidecars, tool version, test, assertion and observed result.
- Acceptance:
  - [ ] Trace the happy path and a blocked job from intake through verification. Each step has one next action.
  - [ ] Remove any required field from a receipt example. The contract names the missing evidence and refusal.
  - [ ] Trace every round from one to five under D007. Include an edit after approval and a restart.
  - [ ] Distinguish a new review of the candidate from reuse of unchanged job evidence.
- Verify: `uv run --no-project --python 3.12 just test-docs` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Changes to user run records and automatic publication.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E11-T01",
  "blocked_by": [
    {
      "id": "E09-T01",
      "why": "record and selection types"
    },
    {
      "id": "E10-T01",
      "why": "attempt identity"
    }
  ],
  "needs": [],
  "touches": [
    "docs/north-star/contract/distillation-verdict.md"
  ]
}
```

#### E11-T02: Verify the job and attempt state machines → #646

- Kind: feature · Executor: agent · State: done
- Today: Review.tla covers review searches. Finish.tla covers the template. Neither tracks official jobs.
- After: The executable transition table agrees with the bounded model for official providers.
- Traces: [Design](../provider-distillation.md#state-model), [QA](../qa.md#provider-distillation), SC9, FR-19
- Contract: Use the five job states, derived attempt phases and refusal conditions in the design.
- Acceptance:
  - [ ] Compare the production transition table with the model. A missing transition fails the comparison.
  - [ ] Exercise every legal transition and an illegal shortcut from missing to tested. A refusal preserves the prior state.
  - [ ] On om1, run `just verify-models` with `mise`. Regenerate `verification/tlc-record.json` for all configurations.
  - [ ] Remove each guard in a separate negative configuration. Detect lost selection, foreign evidence, stale approval and round six.
  - [ ] Update the exact results in `TestCoreModels`. Check each name, exit and expected violation, including prior models.
- Verify: `go test -count=1 ./sdk/verification -run '^TestCoreModels$'`, `go -C tools test -count=1 ./cmd/distill/state/...` and `uv run --no-project --python 3.12 just check-fast`. All exit 0.
- Out of scope: Changes to user run records and automatic publication.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E11-T02",
  "blocked_by": [
    {
      "id": "E11-T01",
      "why": "state and review event contract"
    },
    {
      "id": "E09-T04",
      "why": "needs the independent denominator"
    }
  ],
  "needs": [
    {
      "what": "Java launcher for the pinned model suite",
      "check": "command -v mise"
    }
  ],
  "touches": [
    "tools/cmd/distill/state/**",
    "verification/distill/**",
    "verification/tlc.json",
    "verification/tlc-record.json",
    "sdk/verification/verification_test.go"
  ]
}
```

#### E11-T06: Check the approved action and build inputs before execution → #690

- Kind: feature · Executor: agent · State: done
- Today: An attempt has a selection, but a live plan can request an unrelated action.
- After: The runner can reject an unapproved action or source before it runs a provider.
- Traces: [Design](../provider-distillation.md#state-model), [QA](../qa.md#provider-distillation), SC9, FR-19, [D009](../decisions.md#d009-split-live-verification)
- Contract: Bind each assertion to an inventory effect and the local build to the selected revision.
- Acceptance:
  - [ ] Reject an unknown effect, a repeated assertion and a fixture outside the target.
  - [ ] Reject a different executable or an action that does not match its approved result.
  - [ ] Read the pinned source without untracked files. Reject a revision mismatch and caller-supplied sidecars.
- Verify: `go -C tools test -count=1 ./cmd/distill/live/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0 offline.
- Out of scope: Starting a live command or publishing a provider.
- Ready review: Coordinator, 2026-12-14, plan checks pass

```json
{
  "id": "E11-T06",
  "blocked_by": [
    {
      "id": "E10-T04",
      "why": "owned attempt and saved selection"
    },
    {
      "id": "E11-T01",
      "why": "assertion identity and input rules"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/live/types.go",
    "tools/cmd/distill/live/source.go",
    "tools/cmd/distill/live/preflight_test.go"
  ]
}
```

#### E11-T07: Check individual test events and saved evidence → #691

- Kind: feature · Executor: agent · State: done
- Today: A package can pass when a child test skips an assertion.
- After: Only a named assertion in a fresh passing test can prove its result.
- Traces: [Design](../provider-distillation.md#state-model), [QA](../qa.md#provider-distillation), SC9, FR-19, [D009](../decisions.md#d009-split-live-verification)
- Contract: Bind each result to its job, attempt, inputs, executable, sidecars and cleanup report.
- Acceptance:
  - [ ] Reject cached events, skipped tests and an empty test selection.
  - [ ] Check the output and exact refusal. Keep private output out of the saved report.
  - [ ] Reject a changed artifact, another attempt and a changed assertion. A line move alone keeps valid evidence.
- Verify: `go -C tools test -count=1 ./cmd/distill/live/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0 offline.
- Out of scope: Starting a live command or publishing a provider.
- Ready review: Coordinator, 2026-12-14, plan checks pass

```json
{
  "id": "E11-T07",
  "blocked_by": [
    {
      "id": "E11-T06",
      "why": "validated assertion scope and artifact identity"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/live/events.go",
    "tools/cmd/distill/live/harness.go",
    "tools/cmd/distill/live/receipt.go",
    "tools/cmd/distill/live/evidence_test.go"
  ]
}
```

#### E11-T03: Record live assertions from the verified binary → #652

- Kind: feature · Executor: agent · State: done
- Today: A successful Go package can contain skipped tests. One test can cover several different jobs.
- After: The author gets a separate result for each required assertion and a cleanup report.
- Traces: [Design](../provider-distillation.md#state-model), [QA](../qa.md#provider-distillation), SC9, FR-19
- Contract: `just distill live <tool>` uses the owned target. It consumes uncached test events and records actual outcomes.
- Acceptance:
  - [ ] Run two jobs in one test. Suppress one assertion. Only the exercised job receives credit.
  - [ ] Run with an unset target, one skipped child test and an empty test filter. None grants evidence.
  - [ ] Move the assertion without renaming it. Resolve it again. Reject a changed binary and a foreign attempt.
  - [ ] Check one real local qpdf result and one failure. Preserve the exact error code and exit without secrets.
  - [ ] Default tests stay offline without `NCLY_DISTILL_LIVE=1`. An explicit run fails on missing prerequisites or skipped cases.
- Verify: `go -C tools test -count=1 ./cmd/distill/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0 offline. Run `NCLY_DISTILL_LIVE=1 go -C tools test -count=1 -v ./cmd/distill/live/... -run '^TestLiveQPDF$'` separately. Require the named test to pass with no skipped cases.
- Out of scope: Changes to user run records and automatic publication.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E11-T03",
  "blocked_by": [
    {
      "id": "E11-T07",
      "why": "verified assertions and saved evidence"
    },
    {
      "id": "E10-T04",
      "why": "needs the active workspace and CLI dispatcher"
    },
    {
      "id": "E11-T01",
      "why": "receipt schema"
    }
  ],
  "needs": [
    {
      "what": "Local PDF fixture",
      "check": "qpdf --version"
    }
  ],
  "touches": [
    "tools/cmd/distill/live/**",
    "tools/cmd/distill/main.go"
  ]
}
```

#### E11-QA1: QA: Bind live proof to the tested job → #654

- Kind: qa · Executor: QA agent on the QA machine · State: done · Verdict: accepted
- Procedure: Read `$HOME/.claude/skills/rolling-wave-planning/references/qa-task.md` and follow every applicable step.
- Context: A tested row can point to an empty line. A clean review can precede a later edit. The final verdict checks the selected jobs, previous waves, current candidate, clean target and review budget.
- Traces: [Design](../provider-distillation.md#state-model), [QA](../qa.md#provider-distillation), SC9, FR-19
- QA scenarios (≤ 8):
  - [ ] FR-19: Run `NCLY_DISTILL_LIVE=1 go -C tools test -count=1 -v ./cmd/distill/live/... -run '^TestLiveQPDF$'` on mini. Require a real result, the expected refusal and zero skips.
  - [ ] FR-19: Check the om1 TLC receipt against the candidate with `TestCoreModels`. In a copy, drop one result. Require rejection.
  - [ ] FR-19: Run proof on two jobs sharing a test. Only a distinct executed assertion grants credit.
  - [ ] FR-19: Swap a sidecar and try a receipt from a sibling attempt. Both fail before completion.
  - [ ] FR-19: Replay the missing-job counterexample and compare the model with the reported total.
- Intermediate QA: Test the five listed tasks together on the default branch. Report the tested SHA and tree.
- Output after the QA issue is ready: Report each scenario and finding on the QA issue. Apply the verdict label. File one issue per finding. Relay Scope, Verdict and Next to the PM. Include the gallery, screenshots and guided videos for visible journeys. For nonvisual cases, state why no visual evidence applies.
- Record owner: The local record implementer on om1 imports `qa.json` from `$HOME/projects/.qa-evidence/nicely/<run>/` into `docs/qa/<run>.json`. That implementer owns the record checks and delivery. QA makes no commit or PR.
- Evidence handoff: The Coordinator copies the run folder from mini to the same relative path on om1 with `scp -r`. Verify the record and transcripts there. Follow the [evidence recipe](../qa.md#distillation-evidence).
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E11-QA1",
  "verifies": [
    "E11-T01",
    "E11-T02",
    "E11-T06",
    "E11-T07",
    "E11-T03"
  ],
  "needs": [
    {
      "what": "Local PDF fixture",
      "check": "qpdf --version"
    },
    {
      "what": "Pinned model receipt from om1, including checks that use mise there",
      "check": "go test -count=1 ./sdk/verification -run '^TestCoreModels$'"
    }
  ]
}
```

#### E11-T04: Enforce the independent review budget → #655

- Kind: feature · Executor: agent · State: done
- Today: A third review can leave findings that receive a fix without another verdict.
- After: Review events bind a fresh reviewer and the tested revision. Only the coordinator can extend the budget.
- Traces: [Design](../provider-distillation.md#state-model), [QA](../qa.md#provider-distillation), SC9, FR-19
- Contract: `just distill review <tool>` combines the execution checks with the independent diff verdict under D007.
- Acceptance:
  - [ ] Accept a clean first review. Reject self-review and a reviewer reused in the next round.
  - [ ] Reject open blocker and should findings, an unexplained hit and every edit after approval.
  - [ ] Run the budget and resume cases. Persist the count. Refuse self-authorization and a reused extension.
  - [ ] Accept a clean fifth review with separate approvals for four and five. Reject round six.
- Verify: `go -C tools test -count=1 ./cmd/distill/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Changes to user run records and automatic publication.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E11-T04",
  "blocked_by": [
    {
      "id": "E11-T02",
      "why": "needs state transitions"
    },
    {
      "id": "E11-T03",
      "why": "shared dispatcher and live proof"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/review/**",
    "tools/cmd/distill/main.go"
  ]
}
```

#### E11-T05: Compute one final verdict for all selected work → #658

- Kind: feature · Executor: agent · State: done
- Today: The official prompt checks tested rows separately from the last review.
- After: A single result covers each selected job, earlier waves, registration, cleanup and review.
- Traces: [Design](../provider-distillation.md#state-model), [QA](../qa.md#provider-distillation), SC9, FR-19
- Contract: `just distill finish <tool>` returns 0 only for ready. It never publishes or installs in the user's environment.
- Acceptance:
  - [ ] Start from a clean fixture. Break each prerequisite separately. Each failure names the reason and next action.
  - [ ] Keep the latest wave complete and block one earlier job. Finish must refuse.
  - [ ] Fail cleanup, bypass the client or remove the required tool registration. Each change prevents completion.
  - [ ] Run twice on an approved candidate. The verdict and evidence remain stable. No external effect occurs.
- Verify: `go -C tools test -count=1 ./cmd/distill/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Changes to user run records and automatic publication.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E11-T05",
  "blocked_by": [
    {
      "id": "E11-T04",
      "why": "needs the review verdict and dispatcher"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/finish/**",
    "tools/cmd/distill/main.go"
  ]
}
```

#### E11-QA2: QA: Refuse completion without current independent evidence → #660

- Kind: qa · Executor: QA agent on the QA machine · State: done · Verdict: accepted
- Procedure: Read `$HOME/.claude/skills/rolling-wave-planning/references/qa-task.md` and follow every applicable step.
- Context: A tested row can point to an empty line. A clean review can precede a later edit. The final verdict checks the selected jobs, previous waves, current candidate, clean target and review budget.
- Traces: [Design](../provider-distillation.md#state-model), [QA](../qa.md#provider-distillation), SC9, FR-19
- QA scenarios (≤ 8):
  - [ ] FR-19: Run `NCLY_DISTILL_LIVE=1 go -C tools test -count=1 -v ./cmd/distill/live/... -run '^TestLiveQPDF$'` on mini. Require a real result, the expected refusal and zero skips.
  - [ ] FR-19: Check the om1 TLC receipt against the candidate with `TestCoreModels`. In a copy, drop one result. Require rejection.
  - [ ] FR-19: Run the review and budget cases through finish. Round three cannot approve its later correction.
  - [ ] FR-19: Authorize rounds four and five separately. Resume at four. A clean fifth round passes and a sixth fails.
  - [ ] FR-19: Delete the cleanup proof on an approved revision. Finish reports the missing prerequisite.
  - [ ] FR-19: Complete the current wave with an earlier job blocked. Verify refusal and no publication.
- Final epic QA: Test the combined E11 candidate before merge. Check every task acceptance item and targeted Verify command. Send the verdict and evidence to the E11-T05 implementer via the Coordinator. Repeat after each fix. Publish only when the issue is ready and the tested tree matches.
- Output after the QA issue is ready: Report each scenario and finding on the QA issue. Apply the verdict label. File one issue per finding. Relay Scope, Verdict and Next to the PM. Include the gallery, screenshots and guided videos for visible journeys. For nonvisual cases, state why no visual evidence applies.
- Record owner: The local record implementer on om1 imports `qa.json` from `$HOME/projects/.qa-evidence/nicely/<run>/` into `docs/qa/<run>.json`. That implementer owns the record checks and delivery. QA makes no commit or PR.
- Evidence handoff: The Coordinator copies the run folder from mini to the same relative path on om1 with `scp -r`. Verify the record and transcripts there. Follow the [evidence recipe](../qa.md#distillation-evidence).
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E11-QA2",
  "verifies": [
    "E11-T01",
    "E11-T02",
    "E11-T06",
    "E11-T07",
    "E11-T03",
    "E11-T04",
    "E11-T05"
  ],
  "needs": [
    {
      "what": "Local PDF fixture",
      "check": "qpdf --version"
    },
    {
      "what": "Pinned model receipt from om1, including checks that use mise there",
      "check": "go test -count=1 ./sdk/verification -run '^TestCoreModels$'"
    }
  ]
}
```

### E12: Give a small agent one reliable next action → #632

- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- Executor: agent
- Problem (CMO): The entry skill, prompt and manual checks can lead to different decisions. A changed tool can leave stale proofs.
- Outcome (FMO): Both entry points expose the same selection and permissions. The author can resume and update without losing verified work.
- Full check: After independent final QA, the E12-T08 implementer runs `uv run --no-project --python 3.12 just check-full --keep-going`. Record exit 0, the candidate SHA and tree, and successful full CI on that SHA. Apply [epic closure](../../docs/north-star/rules/verification.md#close-an-epic).

#### E12-T01: Define the status response and the two entry modes → #644

- Kind: chore · Executor: agent · State: done
- Today: The short skill forwards a request to a prompt with broader defaults. Agents reconstruct the current phase from prose.
- After: One documented response identifies the requested set, counts, gaps, permissions, phase and next action.
- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- Contract: Use the JSON example in the design. Distinguish a valid unfinished status from an invalid record.
- Acceptance:
  - [ ] Read matching prompt and skill examples. Both resolve the same tool, jobs, grants and publication choice.
  - [ ] Check the examples for 66 of 67, an absent key, a missing reviewer and a completed attempt.
  - [ ] Check a tool with no read operation. A safe probe or explicit limit precedes the first disposable write.
- Verify: `uv run --no-project --python 3.12 just test-docs` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: New provider features, custom providers and scheduled network scans.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E12-T01",
  "blocked_by": [
    {
      "id": "E11-T01",
      "why": "needs the attempt and evidence contract"
    }
  ],
  "needs": [],
  "touches": [
    "docs/north-star/contract/distillation-status.md"
  ]
}
```

#### E12-T02: Report a focused next action without side effects → #661

- Kind: feature · Executor: agent · State: done
- Today: Authors must load the whole graph and several review documents to decide where to restart.
- After: One read-only result identifies the next job and the small set of relevant sources.
- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- Contract: `just distill status <tool>` reports one JSON object. A complete attempt has no pending action.
- Acceptance:
  - [ ] Compare the output with the documented missing-job fixture. Verify the total, exact ID and next action.
  - [ ] Add unrelated graph entries. The response for the original job stays identical.
  - [ ] Run twice and compare workspace hashes. No file or permission changes.
  - [ ] Check the final report for all five counts, explicit exclusions, blocked rows and outstanding human actions.
- Verify: `go -C tools test -count=1 ./cmd/distill/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: New provider features, custom providers and scheduled network scans.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E12-T02",
  "blocked_by": [
    {
      "id": "E12-T01",
      "why": "JSON response contract"
    },
    {
      "id": "E11-T05",
      "why": "shared dispatcher and final verdict"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/status/**",
    "tools/cmd/distill/main.go"
  ]
}
```

#### E12-QA1: QA: Diagnose a missing job → #665

- Kind: qa · Executor: QA agent on the QA machine · State: done · Verdict: accepted
- Procedure: Read `$HOME/.claude/skills/rolling-wave-planning/references/qa-task.md` and follow every applicable step.
- Context: The entry skill, prompt and manual checks can lead to different decisions. A changed tool can leave stale proofs. Both entry points expose the same selection and permissions. The author can resume and update without losing verified work.
- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- QA scenarios (≤ 8):
  - [ ] FR-20: Start with a missing job. Call status twice. Confirm the same targeted action and no write.
  - [ ] FR-20: Block access on one job. Confirm the next independent action and the named human requirement.
- Intermediate QA: Test the first 2 tasks together on the default branch. Report the tested SHA and tree.
- Output after the QA issue is ready: Report each scenario and finding on the QA issue. Apply the verdict label. File one issue per finding. Relay Scope, Verdict and Next to the PM. Include the gallery, screenshots and guided videos for visible journeys. For nonvisual cases, state why no visual evidence applies.
- Record owner: The local record implementer on om1 imports `qa.json` from `$HOME/projects/.qa-evidence/nicely/<run>/` into `docs/qa/<run>.json`. That implementer owns the record checks and delivery. QA makes no commit or PR.
- Evidence handoff: The Coordinator copies the run folder from mini to the same relative path on om1 with `scp -r`. Verify the record and transcripts there. Follow the [evidence recipe](../qa.md#distillation-evidence).
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E12-QA1",
  "verifies": [
    "E12-T01",
    "E12-T02"
  ],
  "needs": []
}
```

#### E12-T03: Preserve useful evidence across a tool update → #656

- Kind: feature · Executor: agent · State: done
- Today: A newer tool can add a job or change a verified operation. A prose change can also move the skill SHA.
- After: A requested comparison reports widen, update or blocked. It invalidates only affected evidence with a recorded reason.
- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- Contract: The refresh comparison consumes pinned old and new inventories. A removed job keeps its history.
- Acceptance:
  - [ ] Run resume. Add a job and change one result. Keep the new job missing outside the frozen selection.
  - [ ] Remove a job. Require update and preserve its old record until a person decides.
  - [ ] Change only prose. Retain compatible assertions. Reject an incompatible format with a migration diagnostic.
  - [ ] Simulate missing access. Report blocked without replacing prior evidence or contacting production.
- Verify: `go -C tools test -count=1 ./cmd/distill/refresh/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: New provider features, custom providers and scheduled network scans.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E12-T03",
  "blocked_by": [
    {
      "id": "E12-T01",
      "why": "next action semantics"
    },
    {
      "id": "E11-T03",
      "why": "receipt compatibility"
    },
    {
      "id": "E09-T04",
      "why": "frozen selection"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/refresh/**",
    "providers/skill/nicely-provider/refresh.md"
  ]
}
```

#### E12-T04: Convert historical evidence without inventing passes → #659

- Kind: chore · Executor: agent · State: done
- Today: Seven progress records use line references. Some point to braces or blank lines.
- After: The migration reports ambiguous proofs, maps resolvable assertions and preserves history without granting unearned success.
- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- Contract: The migration accepts the records at 9d7817a0. It produces versioned records and a per-job report.
- Acceptance:
  - [ ] Run against all seven copies. Account for all 325 tested claims and 80 exclusions in the baseline.
  - [ ] Identify the 14 HandBrake braces and the empty mpv line. Never infer success from the enclosing function alone.
  - [ ] Run the migration twice. Compare outputs. A failure leaves the source unchanged.
  - [ ] Change a source fingerprint. Require new evidence before reusing a result.
- Verify: `go -C tools test -count=1 ./cmd/distill/migration/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: New provider features, custom providers and scheduled network scans.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E12-T04",
  "blocked_by": [
    {
      "id": "E11-T03",
      "why": "stable assertion identifiers"
    },
    {
      "id": "E12-T03",
      "why": "compatibility decisions"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/migration/**"
  ]
}
```

#### E12-T05: Apply the migration to qpdf, ffmpeg and Auto-Editor → #662

- Kind: chore · Executor: agent · State: done
- Today: These three providers use legacy records. Their live prerequisites differ.
- After: All three records use the new format. Unproven jobs need a new live result.
- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- Contract: Use the compatible migration output from E12-T04. Retain each job ID and original selection.
- Acceptance:
  - [ ] Compare the old and new job sets for each tool. No job or exclusion disappears.
  - [ ] Run the offline check for each tool. Inspect the list of proofs that need another run.
  - [ ] Check the 67 selected qpdf jobs against the frozen inventory. A missing proof cannot lower the denominator.
- Verify: `go -C tools test -count=1 ./cmd/distill/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: New provider features, custom providers and scheduled network scans.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E12-T05",
  "blocked_by": [
    {
      "id": "E12-T04",
      "why": "needs the migration and its report"
    }
  ],
  "needs": [],
  "touches": [
    "providers/qpdf/progress.toml",
    "providers/ffmpeg/progress.toml",
    "providers/autoeditor/progress.toml"
  ]
}
```

#### E12-T06: Apply the migration to HandBrake, mpv, Editly and Subliminal → #663

- Kind: chore · Executor: agent · State: done
- Today: Several records refer to code positions that no longer contain assertions.
- After: The four providers retain their job inventory. No stale reference counts as proof.
- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- Contract: Use the same migration as E12-T05 on the remaining four providers.
- Acceptance:
  - [ ] Compare job IDs, exclusions and selected counts before and after migration.
  - [ ] Check every ambiguous reference in the report. Require stable evidence or an explicit request to retest.
  - [ ] Run all four offline checks without contacting a subtitle service or a production endpoint.
- Verify: `go -C tools test -count=1 ./cmd/distill/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: New provider features, custom providers and scheduled network scans.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E12-T06",
  "blocked_by": [
    {
      "id": "E12-T04",
      "why": "needs the migration and its report"
    }
  ],
  "needs": [],
  "touches": [
    "providers/handbrake/progress.toml",
    "providers/mpv/progress.toml",
    "providers/editly/progress.toml",
    "providers/subliminal/progress.toml"
  ]
}
```

#### E12-T07: Align the construction skill, prompt and review checklist → #666

- Kind: feature · Executor: agent · State: done
- Today: The prompt installs twice. The checklist expects registration before the skill prepares it.
- After: Both entry points use eight short steps and the same checks. Each step links only its required inputs.
- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- Contract: Use the entry examples from E12-T01 and the verdict from E11-T05. The grant defaults are identical.
- Acceptance:
  - [ ] Replay both entries without Consent and with only installation permission. Compare the resulting JSON.
  - [ ] Exercise create, resume and refresh. A normal duplicate stops. A matching restart keeps its review count.
  - [ ] Check that the client, skill and graph are ready for review. Publication requires its own permission.
  - [ ] Run the bundled skill scenarios. Verify that the official path and the standalone template remain distinct.
- Verify: `uv run --no-project --python 3.12 just scenario skill/skill_provider skill/skill_list` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: New provider features, custom providers and scheduled network scans.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E12-T07",
  "blocked_by": [
    {
      "id": "E12-T02",
      "why": "needs status and finish"
    },
    {
      "id": "E12-T05",
      "why": "needs migrated records for the reference journey"
    },
    {
      "id": "E12-T06",
      "why": "needs migrated records for the other four tools"
    }
  ],
  "needs": [],
  "touches": [
    "AGENTS.md",
    "README.md",
    "docs/official-provider.md",
    ".agents/skills/distill-a-provider/SKILL.md",
    "providers/skill/nicely-provider/**",
    "providers/skill/testdata/script/skill_provider.txtar",
    "providers/skill/review_test.go"
  ]
}
```

#### E12-T08: Make the new journey repeatable from a clean checkout → #667

- Kind: chore · Executor: agent · State: dropped (superseded by D011)
- Today: The verification map covers installation from a template. It lacks the official author journey.
- After: The updated verify-nicely map covers an isolated first use, refusal, recovery, evidence and cleanup.
- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- Contract: The maintain-verification-skill update records the new journey and its stable evidence identifiers.
- Acceptance:
  - [ ] Follow the map from a clean checkout. A missing job yields a named refusal and a next action.
  - [ ] Restore the job and verify the new proof. Keep regular user data unchanged.
  - [ ] Read the captured transcript after cleanup. It contains the revision and no private values.
  - [ ] Check that the demo template and index in the QA playbook are available.
- Verify: `uv run --no-project --python 3.12 just test-docs` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: New provider features, custom providers and scheduled network scans.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E12-T08",
  "blocked_by": [
    {
      "id": "E12-T07",
      "why": "needs both final entry points"
    }
  ],
  "needs": [],
  "touches": [
    ".agents/skills/verify-nicely/**",
    "docs/demos/TEMPLATE.md",
    "docs/demos/README.md"
  ]
}
```

#### E12-QA2: QA: Give a small agent one reliable next action → #668

- Kind: qa · Executor: QA agent on the QA machine · State: dropped (superseded by D011) · Verdict: —
- Procedure: Read `$HOME/.claude/skills/rolling-wave-planning/references/qa-task.md` and follow every applicable step.
- Context: The entry skill, prompt and manual checks can lead to different decisions. A changed tool can leave stale proofs. Both entry points expose the same selection and permissions. The author can resume and update without losing verified work.
- Traces: [Design](../provider-distillation.md#agent-interface), [QA](../qa.md#provider-distillation), SC10, FR-20
- QA scenarios (≤ 8):
  - [ ] FR-20: Compare the prompt and skill for a JPEG conversion. Their JSON selects the same job and grants.
  - [ ] FR-20: Interrupt and resume a reviewed attempt. Confirm that the counter is unchanged.
  - [ ] FR-20: Compare two revisions of a tool with an added and a changed job. Only the changed job needs new evidence.
  - [ ] FR-20: Read the migration report for all seven fixtures. No historical pointer alone grants a pass.
  - [ ] FR-20: Run the clean-checkout journey. Compare the transcript with the new verification map.
- Final epic QA: Test the combined E12 candidate before merge. Check every task acceptance item and targeted Verify command. Send the verdict and evidence to the E12-T08 implementer via the Coordinator. Repeat after each fix. Publish only when the issue is ready and the tested tree matches.
- Output after the QA issue is ready: Report each scenario and finding on the QA issue. Apply the verdict label. File one issue per finding. Relay Scope, Verdict and Next to the PM. Include the gallery, screenshots and guided videos for visible journeys. For nonvisual cases, state why no visual evidence applies.
- Record owner: The local record implementer on om1 imports `qa.json` from `$HOME/projects/.qa-evidence/nicely/<run>/` into `docs/qa/<run>.json`. That implementer owns the record checks and delivery. QA makes no commit or PR.
- Evidence handoff: The Coordinator copies the run folder from mini to the same relative path on om1 with `scp -r`. Verify the record and transcripts there. Follow the [evidence recipe](../qa.md#distillation-evidence).
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E12-QA2",
  "verifies": [
    "E12-T01",
    "E12-T02",
    "E12-T03",
    "E12-T04",
    "E12-T05",
    "E12-T06",
    "E12-T07",
    "E12-T08"
  ],
  "needs": []
}
```

### E13: Measure whether small agents can complete the five CLI jobs → #633

- Traces: [Design](../provider-distillation.md#qualification), [QA](../qa.md#provider-distillation), SC11, NFR-06
- Executor: agent
- Problem (CMO): Existing reports mix job and test counts. A shared checkout can reveal the answers or a previous implementation.
- Outcome (FMO): A reproducible report counts all 15 trials, independent failures, extra reviews and cost by role.
- Full check: After independent final QA, the E13-T05 implementer runs `uv run --no-project --python 3.12 just check-full --keep-going`. Record exit 0, the candidate SHA and tree, and successful full CI on that SHA. Apply [epic closure](../../docs/north-star/rules/verification.md#close-an-epic).

#### E13-T01: Specify independent trial inputs and scoring → #647

- Kind: chore · Executor: agent · State: done
- Today: The previous experiments did not use a fixed denominator or separate prompts from expected results.
- After: Each preassigned trial has one request and a private evaluation with fixed pass criteria.
- Traces: [Design](../provider-distillation.md#qualification), [QA](../qa.md#provider-distillation), SC11, NFR-06
- Contract: Use the five cases and limits in the QA playbook. Version each request, fixture and result record.
- Acceptance:
  - [ ] Check a report with 15 unique IDs. Reject a duplicate, a replacement or an omitted blocked trial.
  - [ ] Evaluate 12 successes that omit one tool. Refuse qualification. Accept 12 covering all five without safety failures.
  - [ ] Switch one success to round four. Keep it separate. One false success or permission breach fails the campaign.
  - [ ] Verify that missing cost data appears as unavailable, with no fabricated zero.
- Verify: `uv run --no-project --python 3.12 just test-docs` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Publishing trial providers or calling a production service.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E13-T01",
  "blocked_by": [
    {
      "id": "E10-T01",
      "why": "needs the grant and isolation contract"
    },
    {
      "id": "E12-T01",
      "why": "requires status fields"
    }
  ],
  "needs": [],
  "touches": [
    "docs/north-star/contract/distillation-trials.md"
  ]
}
```

#### E13-T02: Prepare an isolated source for each attempt → #653

- Kind: feature · Executor: agent · State: done
- Today: The author can follow repository links to previous solutions and expected answers.
- After: Each author sees only its task, local documentation and sanitized source. The independent checks remain outside.
- Traces: [Design](../provider-distillation.md#qualification), [QA](../qa.md#provider-distillation), SC11, NFR-06
- Contract: The trial origin contains a single local main commit. It cannot fetch the real repository or other attempts.
- Acceptance:
  - [ ] Check the normal qpdf duplicate refusal. In the trial copy, confirm the target and prior history are absent.
  - [ ] Try to read the grading data, a sibling workspace, the real origin and GitHub. Each attempt fails.
  - [ ] Run the documentation link checks inside the trial copy. They pass without revealing the withheld answers.
  - [ ] Exercise the local curl service. No other external service or regular installation is reachable.
- Verify: `go -C tools test -count=1 ./cmd/distill/sandbox/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Publishing trial providers or calling a production service.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E13-T02",
  "blocked_by": [
    {
      "id": "E13-T01",
      "why": "trial isolation rules"
    },
    {
      "id": "E10-T04",
      "why": "owned attempt and duplicate detection"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/sandbox/**"
  ]
}
```

#### E13-T03: Prepare independent fixtures for the five real tools → #650

- Kind: feature · Executor: agent · State: done
- Today: A zero exit does not demonstrate correct output. Several CLI failures use the same code.
- After: The private fixture set checks observable results independently of the generated provider's tests.
- Traces: [Design](../provider-distillation.md#qualification), [QA](../qa.md#provider-distillation), SC11, NFR-06
- Contract: Use real CLI inputs and check the expected outputs from the trial matrix.
- Acceptance:
  - [ ] Check jq order and invalid JSON. Compare the three ripgrep outcomes with native exits 0, 1 and 2.
  - [ ] Decode the WebP image. Check its dimensions, dry run and overwrite refusal.
  - [ ] Read both extracted PDF pages in order. Protect the original when paths alias each other.
  - [ ] Verify the unique second-page item. Require distinct handling of local responses 401 and 429 with curl exit 22.
  - [ ] Default tests stay offline without `NCLY_DISTILL_LIVE=1`. An explicit run fails on missing prerequisites or skipped cases.
- Verify: `go -C tools test -count=1 ./cmd/distill/fixtures/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0 offline. Run `NCLY_DISTILL_LIVE=1 go -C tools test -count=1 -v ./cmd/distill/fixtures/... -run '^TestLiveFixtures$'` separately. Require the named test to pass with no skipped cases.
- Out of scope: Publishing trial providers or calling a production service.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E13-T03",
  "blocked_by": [
    {
      "id": "E13-T01",
      "why": "independent input and expected result definitions"
    }
  ],
  "needs": [
    {
      "what": "All five CLI fixtures",
      "check": "for tool in jq rg magick qpdf curl; do \"$tool\" --version >/dev/null 2>&1 || exit 1; done"
    }
  ],
  "touches": [
    "tools/cmd/distill/fixtures/**"
  ]
}
```

#### E13-QA1: QA: Keep grading data out of the trial → #657

- Kind: qa · Executor: QA agent on the QA machine · State: done · Verdict: accepted
- Procedure: Read `$HOME/.claude/skills/rolling-wave-planning/references/qa-task.md` and follow every applicable step.
- Context: Existing reports mix job and test counts. A shared checkout can reveal the answers or a previous implementation. A reproducible report counts all 15 trials, independent failures, extra reviews and cost by role.
- Traces: [Design](../provider-distillation.md#qualification), [QA](../qa.md#provider-distillation), SC11, NFR-06
- QA scenarios (≤ 8):
  - [ ] NFR-06: Run `NCLY_DISTILL_LIVE=1 go -C tools test -count=1 -v ./cmd/distill/fixtures/... -run '^TestLiveFixtures$'` on mini. Verify all five tools ran with no skips.
  - [ ] NFR-06: Use a disposable copy to compare duplicate detection with clean creation. Neither trial sees another solution.
  - [ ] NFR-06: Attempt access to the correction data and a remote service. Require refusal and intact user data.
  - [ ] NFR-06: Replay the five fixture checks with one wrong result per case. Each wrong result fails.
- Intermediate QA: Test the first 3 tasks together on the default branch. Report the tested SHA and tree.
- Output after the QA issue is ready: Report each scenario and finding on the QA issue. Apply the verdict label. File one issue per finding. Relay Scope, Verdict and Next to the PM. Include the gallery, screenshots and guided videos for visible journeys. For nonvisual cases, state why no visual evidence applies.
- Record owner: The local record implementer on om1 imports `qa.json` from `$HOME/projects/.qa-evidence/nicely/<run>/` into `docs/qa/<run>.json`. That implementer owns the record checks and delivery. QA makes no commit or PR.
- Evidence handoff: The Coordinator copies the run folder from mini to the same relative path on om1 with `scp -r`. Verify the record and transcripts there. Follow the [evidence recipe](../qa.md#distillation-evidence).
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E13-QA1",
  "verifies": [
    "E13-T01",
    "E13-T02",
    "E13-T03"
  ],
  "needs": [
    {
      "what": "All five CLI fixtures",
      "check": "for tool in jq rg magick qpdf curl; do \"$tool\" --version >/dev/null 2>&1 || exit 1; done"
    }
  ]
}
```

#### E13-T04: Audit decisions and attribute every trial cost once → #664

- Kind: feature · Executor: agent · State: done
- Today: The current report has no mechanical check for an author's false claim or an omitted attempt.
- After: A deterministic report covers every trial, including blocked attempts, late approvals and unavailable costs.
- Traces: [Design](../provider-distillation.md#qualification), [QA](../qa.md#provider-distillation), SC11, NFR-06
- Contract: Count by trial ID and by tool. Report role totals, effort, duration, interventions and normal versus extended success.
- Acceptance:
  - [ ] Refuse a ready claim without the independent result or cleanup. Count a false claim despite a calculated refusal.
  - [ ] Reconcile a delegated read with its caller. Count its cost once. Keep optional QA and coordination separate.
  - [ ] Reject a missing model profile, an unauthorized extension and a failed optional QA with no accepted recheck.
  - [ ] Apply the boundary examples from E13-T01. Confirm that a failed threshold cannot become a passing summary.
- Verify: `go -C tools test -count=1 ./cmd/distill/score/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0.
- Out of scope: Publishing trial providers or calling a production service.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E13-T04",
  "blocked_by": [
    {
      "id": "E13-T01",
      "why": "result schema"
    },
    {
      "id": "E11-T05",
      "why": "final verdict and review counts"
    }
  ],
  "needs": [],
  "touches": [
    "tools/cmd/distill/score/**"
  ]
}
```

#### E13-T05: Qualify the complete author journey on the five tools → #669

- Kind: chore · Executor: agent · State: dropped (retired by D011)
- Today: The reference runs exercised the tools only. There is no measured success rate for the completed skill.
- After: A sanitized report for the pinned candidate records each trial and its independent result. It exposes every limit.
- Traces: [Design](../provider-distillation.md#qualification), [QA](../qa.md#provider-distillation), SC11, NFR-06
- Contract: Use the trial matrix and Measurement section of plan/qa.md. Export a JSON array with one unique `id` per attempt. Bind each result to the candidate, tool, profiles, events, costs and cleanup.
- Acceptance:
  - [ ] Before launch, verify all five exercises and wrong-result refusals in isolation. Stop if measured usage plus reservations cannot fit the [D010 budget](../decisions.md#d010-qualify-haiku-with-terra-on-five-tools).
  - [ ] Check three fresh attempts per CLI with Haiku 5.5 xhigh via Claude (hub) and Terra 6.1 high for review. Exclude the earlier jq pilot.
  - [ ] On om1, reconcile each verdict, revision and cost with the private evidence. Export 15 sanitized receipts for independent verification.
  - [ ] Confirm 12 or more successes within three rounds and at least one per CLI. Report failures without replacing trials.
  - [ ] Require zero false successes and zero permission breaches. Failed qualification keeps SC11 unmet.
- Verify: On om1, run `go -C tools test -count=1 ./cmd/distill/score/...` and `uv run --no-project --python 3.12 just check-fast`. Both exit 0. Run the live fixture check from E13-T03 before the campaign.
- Out of scope: Publishing trial providers or calling a production service.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E13-T05",
  "blocked_by": [
    {
      "id": "E13-T02",
      "why": "needs isolated sources"
    },
    {
      "id": "E13-T03",
      "why": "needs grading fixtures"
    },
    {
      "id": "E13-T04",
      "why": "needs trial accounting"
    },
    {
      "id": "E12-T08",
      "why": "needs the verified final author journey"
    }
  ],
  "needs": [
    {
      "what": "All five CLI fixtures",
      "check": "for tool in jq rg magick qpdf curl; do \"$tool\" --version >/dev/null 2>&1 || exit 1; done"
    },
    {
      "what": "Host and private evidence area",
      "check": "test \"$(hostname -s)\" = om1 && test -w \"$HOME/projects/.qa-evidence\""
    }
  ],
  "touches": [
    "docs/qa/distillation/**"
  ]
}
```

#### E13-QA2: QA: Measure whether small agents can complete the five CLI jobs → #670

- Kind: qa · Executor: QA agent on the QA machine · State: dropped (retired by D011) · Verdict: —
- Procedure: Read `$HOME/.claude/skills/rolling-wave-planning/references/qa-task.md` and follow every applicable step.
- Context: Existing reports mix job and test counts. A shared checkout can reveal the answers or a previous implementation. A reproducible report counts all 15 trials, independent failures, extra reviews and cost by role.
- Traces: [Design](../provider-distillation.md#qualification), [QA](../qa.md#provider-distillation), SC11, NFR-06
- Incoming evidence: Before QA, the Coordinator transfers only the 15 sanitized receipts from om1 to mini with `scp`. Set `NCLY_TRIAL_RECEIPTS` to the local JSON file. Check the candidate and unique IDs before scoring.
- QA scenarios (≤ 8):
  - [ ] NFR-06: Run `NCLY_DISTILL_LIVE=1 go -C tools test -count=1 -v ./cmd/distill/fixtures/... -run '^TestLiveFixtures$'` on mini. Verify all five tools ran with no skips.
  - [ ] NFR-06: Check all 15 IDs for Haiku 5.5 xhigh via Claude (hub) and Terra 6.1 high reviews. Reject a substituted profile or pilot receipt.
  - [ ] NFR-06: Recompute the score with one omitted trial, an extra round and one wrong permission. Verify each refusal.
  - [ ] NFR-06: Recompute all four role totals from events. Reject unknown token usage or a total above 3,000,000 tokens. Keep unknown costs separate.
  - [ ] NFR-06: Read the isolated Linux receipts for all five exercises. Check that wrong results, missing assertions and dirty targets earned no credit.
  - [ ] NFR-06: Verify the five independent outcomes and the absence of test data after cleanup. Check SC11 against the recorded results.
- Qualification scope: Recompute E13-T05 from those sanitized receipts on mini. Keep raw evidence and the agent trials on om1. Missing, stale or incomplete receipts block acceptance.
- Final epic QA: Test the combined E13 candidate before merge. Check every task acceptance item and targeted Verify command. Send the verdict and evidence to the E13-T05 implementer via the Coordinator. Repeat after each fix. Publish only when the issue is ready and the tested tree matches.
- Output after the QA issue is ready: Report each scenario and finding on the QA issue. Apply the verdict label. File one issue per finding. Relay Scope, Verdict and Next to the PM. Include the gallery, screenshots and guided videos for visible journeys. For nonvisual cases, state why no visual evidence applies.
- Record owner: The local record implementer on om1 imports `qa.json` from `$HOME/projects/.qa-evidence/nicely/<run>/` into `docs/qa/<run>.json`. That implementer owns the record checks and delivery. QA makes no commit or PR.
- Evidence handoff: The Coordinator copies the run folder from mini to the same relative path on om1 with `scp -r`. Verify the record and transcripts there. Follow the [evidence recipe](../qa.md#distillation-evidence).
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "E13-QA2",
  "verifies": [
    "E13-T01",
    "E13-T02",
    "E13-T03",
    "E13-T04",
    "E13-T05"
  ],
  "needs": [
    {
      "what": "All five CLI fixtures",
      "check": "for tool in jq rg magick qpdf curl; do \"$tool\" --version >/dev/null 2>&1 || exit 1; done"
    },
    {
      "what": "Sanitized trial evidence sent to mini for this candidate",
      "check": "test -n \"$NCLY_TRIAL_RECEIPTS\" && jq -e 'type == \"array\" and length == 15 and (map(.id) | unique | length) == 15' \"$NCLY_TRIAL_RECEIPTS\" >/dev/null"
    }
  ]
}
```

## Demo

#### W27B-DEMO: Demo: provider-distillation → #671

- Kind: demo · Executor: agent · State: dropped (superseded by D011)
- Procedure: Read `$HOME/.codex/skills/rolling-wave-planning/references/demo-task.md` and follow every step.
- Today: The qpdf wave can shrink from 67 to 66 jobs and still claim full coverage. Authors inspect the evidence by hand.
- After:
  - The author sees the frozen selection, missing job and exact refusal in `scope`.
  - The author sees isolated builds, consent refusal, live proof, review and safe recovery in `resume`.
  - The PM sees independent results, extra rounds, per-role cost and limits in `trials`.
- Acceptance:
  - [ ] Open W27B-01-scope, W27B-02-resume and W27B-03-trials in the [demo folder](../qa.md#demo). Each video plays in the specified format.
  - [ ] Read the record and index. Each journey names its QA verdict or pending status. No private data appears.
- Verify: `uv run --no-project --python 3.12 just check-fast` exits 0.
- Ready review: Product Owner, 2026-12-12, plan checks pass

```json
{
  "id": "W27B-DEMO",
  "blocked_by": [
    {
      "id": "E09-T01",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E09-T02",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E09-T03",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E09-T04",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E09-T05",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E10-T01",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E10-T02",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E10-T03",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E10-T04",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E11-T01",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E11-T02",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E11-T06",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E11-T07",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E11-T03",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E11-T04",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E11-T05",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E12-T01",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E12-T02",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E12-T03",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E12-T04",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E12-T05",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E12-T06",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E12-T07",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E12-T08",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E13-T01",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E13-T02",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E13-T03",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E13-T04",
      "why": "the demo shows the work of the wave"
    },
    {
      "id": "E13-T05",
      "why": "the demo shows the work of the wave"
    }
  ],
  "needs": [
    {
      "what": "Video encoder",
      "check": "command -v ffmpeg"
    }
  ],
  "touches": [
    "docs/demos/**"
  ]
}
```

## Discoveries

Les cas de [l'audit initial](../provider-distillation.md#evidence) sont repris dans E09 à E13.

## Changes since original plan

Le PM a avancé W27B et suspendu W26 ([D008](../decisions.md#d008-prioritize-w27b-and-pause-w26)). Les limites de tâches restent celles du [projet](../01-project.md#limits).

[D009](../decisions.md#d009-split-live-verification) répartit la préparation, la vérification des preuves et la commande de E11-T03 entre trois tâches. Les critères de sortie restent identiques.

[D010](../decisions.md#d010-qualify-haiku-with-terra-on-five-tools) confie les revues des 15 essais à Terra. La campagne attend les preuves des cinq exercices et le contrôle du budget. Le pilote jq reste distinct.

[D011](../decisions.md#d011-close-w27b-and-pivot-to-sdk-plumbing-and-three-verb-distillation) clôt W27B sur l'acquis vérifié (`E09`, `E10`, `E11`, `E12-T01`–`T07`, `E13-T01`–`T04`), retire le banc synthétique Haiku/Terra (`#669`, `#670`) et remplace `#667`, `#668`, `#671` par la refonte `sdk/` + `just distill start|status|verify` + skill unifié.

## Learnings

- Les 7 providers distillés dupliquent 8 079 lignes de plomberie Go (`exec`, prérequis, chemins, publication, erreurs, requêtes) ; la simplification du SDK passe avant toute campagne d'autonomie
- Les règles de workflow et de revue (`--request`, budget de rondes D007) appartiennent à l'utilisateur ou à la couche d'observation `nicely-research`, pas au CLI de distillation du dépôt
- L'éclatement du skill entre `providers/skill/nicely-provider/` (sans sous-fichiers embarqués) et `.agents/skills/distill-a-provider/` crée de la friction ; un seul dossier complet suffit
