# UAT ledger

This file answers one question: which UATs ran, with which verdict and measurements, what stays open, and where did each correction land? Add one row per UAT, newest first. The issue holds the detail.

| UAT | Subject | Template | Verdict | Date | Follow-ups |
|---|---|---|---|---|---|
| [#346](https://github.com/pascalandy/nicely/issues/346) | video-convert v0.1.2 on a real video, from a fresh agent | v0.23.1 | accepted with reservations | 2026-10-28 | [#350](https://github.com/pascalandy/nicely/issues/350) closed, [#351](https://github.com/pascalandy/nicely/issues/351), [#352](https://github.com/pascalandy/nicely/issues/352) |
| [#195](https://github.com/pascalandy/nicely/issues/195) | Forms and grants of M07 and M08 | n/a | pending | | |

The Template column gives `_commit` from the `.copier-answers.yml` of the provider.

## Lessons for the template

| UAT | Lesson | Issue |
|---|---|---|
| #346 | The dry run accepted a fake file that the run refused with `RUNTIME` | #350 |
| #346 | The wrapped program accepts a still image that the domain should refuse | #351 |
| #346 | The skill does not say where the error goes with `--json` | #352 |
| #346 | A fresh agent found `ncly` only after a detour. One `AGENTS.md` line now names `ncly skill view nicely`, and a fresh agent must retest it | #346 |

## Economy measurements

Add one row per UAT that measured the common commands of the [budgets](north-star.md#budgets), newest first. Each cell gives the larger size in bytes, with `--json` or without it. The error cell gives stderr; the others give stdout.

| UAT | Provider | `skill view nicely` | `skill view <slug>` | `describe` | `describe <cmd>` | `doctor <slug>` | Dry run | Run | Error |
|---|---|---|---|---|---|---|---|---|---|
| Reference, `052b3184` | video-convert v0.1.2 | 2,071 | 1,278 | 2,036 | 3,743 | 181 | 241 | 169 | 200 |

The reference row set the budgets on 2026-10-29, on the Linux test host, with a 2-second clip that ffmpeg made. Its `describe video convert --json` counts 1,002 tokens with `o200k_base`. #375 measured 3,830 bytes for it on `71125d9`.

## Corrections

Add one row per correction, newest first, as step 4 of [Move a correction](../explanation/decisions/D068-verification-map.md#move-a-correction) asks.
Level is the level of D068 where the correction landed, from 1 to 4. Owner is A, B, or C.
A correction that lands below the highest level that can prevent its failure says so in its Failure cell.
`just test` refuses another Level or Owner.

| Correction | Failure | Level | Owner |
|---|---|---|---|
| Review searches | The provider review gave its checks as searches that a reviewer runs. At the parent of dbae1100, its exit 75 search missed `contract.Temporary`, and its catalog search missed `errors.New`. At the parent of dca6b5c2, its Python search missed `"python3"`. A test now runs each search on a planted provider. One table of `review_verdict_test.go`, which `verification/review` checks with TLC, decides each verdict. The test runs only vetted rg and awk searches, never a shell | 2 | A |
| Restated claims | At the parent of 301ac4b4, a contract counted eleven recipes above twelve, and XT-103 still waited for the shipped M18. The docs check now compares these two claims with their source. One table of `counts.go`, which `verification/claims` checks with TLC, reads each count and its list. Each other sentence still needs a reader | 2 | A |
| [#188](https://github.com/pascalandy/nicely/issues/188) | At the parent of e08b3e98, a deadline within 25 ms after the exit turned exit 0 into SIGTERM. Later fixes of `Run` added the booleans `stopped` and `Completion`. `sdk/runner` now ends a program only through one table of moves, which `verification/runner` checks with TLC | 1 | A |
| Discarded streams | At b695c8ba, a descendant held the pipe of `Stdout: io.Discard`, and the call waited for the drain limit. The COR-104-T2 analyzer refused only the literal, and no variable. `sdk/runner` now gives `io.Discard` the null device | 1 | A |
| [#564](https://github.com/pascalandy/nicely/issues/564) | At b01764a0, `signoff_replay.go` gave the Stdout and Stderr of `go test` two writers that shared one buffer, and `just check` panicked at random in CI. Level 1 waits: production files still start children with `os/exec` outside `sdk/runner`, the one owner that serializes streams | 2 | A |
| [#468](https://github.com/pascalandy/nicely/issues/468) | In #427, equal host and worker cancellation budgets killed the provider handler before it removed private conversion staging | 2 | A |
| [#462](https://github.com/pascalandy/nicely/issues/462) | In #427, user-accepted metadata retention could not pass either privacy Output case. Omitting `-private` failed, and the retained author failed its scan. Review exposed accepted rows with no retained-data description, or with a placeholder beside that description | 2 | A |
| COR-104-T7 | In the builds of 2026-10-30, a failed hard link of a create fell back to a check and a rename over the output. N3 of COR-104 found it. A host with hard links never ran that fallback, and no check could remove an ability | 2 | A |
| COR-104-T5 | At the parent of 86d24e83, a prefix match of `acceptance.sh` accepted 30 lines for 3. In #425, no test file held private text in a block that a reader needs, and two builds kept it. The reviewer still judges that a reader and a reference are independent | 2 | A |
| COR-104-T8 | On 2026-11-02, the pinned URL of TLC v1.8.0 served other bytes, and only the digest check of video-convert stopped them. At the parent of 59d33f38, a finding of this round with no state passed finish, which the finish model now shows | 2 | A |
| COR-104-T6 | In #425, a dry run passed, and the run failed on a destination with no hard link. No form named the abilities of the destination. Level 2 waits for the check of COR-104-T7 that removes an ability, so a reason covers each operation | 2 | A |
| COR-104-T9 | #427: no rule said where the first build of a provider of v0.23.4 starts after `just update`. Finish accepted the update commit as its Intake, with the example facts of the template | 2 | B |
| COR-104-T4 | Finish parsed review prose: a finding with no state passed it at the parent of 59d33f38, and free-form grades of #422 hid from the parser | 1 | A |
| COR-104-T3 | At the parent of 09809608, the lifecycle check of the kit passed `os.Environ()`, so an invalid `NCLY_CONFIG` reached `ncly`. At the parent of e35bd0bb, check ran `go test` outside the notice file, and a passing package hid its notices | 1 | A |
| COR-104-T2 | At b695c8ba, `extensions/agent` gave a `runner.Program` `Stdout: io.Discard`, and only a review found the held pipe of 3e6a4eff. Level 1, an explicit output choice in `sdk/runner`, waits under Later of COR-104 | 2 | A |
| COR-104-T1 | At 7f3ae60e, `ledger_history.go` enforced rules that no row of the template rule index named until b3dc8b48 | 2 | A |
