# Test kit

The [core rule index](README.md) lists SDK checks by owner.
This part holds rules S09 to S18 and K01 to K08 for `sdk/providertest/`.

| ID | Rule | Source | Enforced by |
|---|---|---|---|
| S09 | A provider repository runs the kit from one Go test | [providertest.go][kit] | [Kit test][kit-test], partial: nothing refuses a deleted call |
| S10 | The kit checks the links of the manifest, the skill, the spec, the scenarios, and the version | [providertest.go][kit] | [Kit test][kit-test], [links.go][links] |
| S11 | Build the pinned host and the provider, install them in scratch, then run examples and scenarios | [providertest.go][kit] | [providertest.go][kit], [build.go][kit-build], [kit test][kit-test], [examples test][examples-test] |
| S12 | Credit coverage only for checked JSON answers or declared text results | [providertest.go][kit] | [scenario.go][kit-scenario], [calls test][calls-test] |
| S13 | The kit checks answers, exits, cancellation, and protected pairs in scenarios and direct handler tests | [providertest.go][kit] | [Refuses][kit-refuses], [Handler test][kit-refuses-test], [Cancels][kit-cancels], [Cancels test][kit-cancels-test], [Answer schema][answer-schema], [kit test][kit-test], [paired test][paired-test], [protect test][protect-test] |
| S14 | Scenarios get scratch HOME and XDG folders, sentinel keys, no keychain bus, and no caller providers | [providertest.go][kit] | [providertest.go][kit], [isolation test][isolation-test], [install test][kit-install-test], partial: absolute paths stay readable |
| S15 | The kit imports no internal package of core | [providertest.go][kit] | [Lint config][golangci], partial: test files are exempt |
| S16 | Build the host, the provider, and the fake child from Go source | [providertest.go][kit], [fake/main.go][fake] | [build.go][kit-build], [kit test][kit-test] |
| S17 | Copy each program to its run location, and never hard-link it | [providertest.go][kit] | Prose only |
| S18 | Each failure of the kit names the file, the missing link, and the fix | [providertest.go][kit] | [Kit test][kit-test], partial: its negative fixtures |
| K01 | A competing writer keeps its output during a forced replacement or creation | [Direct handler tests](../contract/direct-handler-tests.md) | [Writer](../../../sdk/providertest/writer.go), [Writer test](../../../sdk/providertest/writer_test.go) |
| K02 | Refuse damaged files unless the format permits that variant | [Direct handler tests](../contract/direct-handler-tests.md) | [Damage](../../../sdk/providertest/damage.go), [Damage test](../../../sdk/providertest/damage_test.go) |
| K03 | Each first-party file command needs a disturbance case | [Direct handler tests](../contract/direct-handler-tests.md) | [Coverage](../../../tools/cmd/plan/file_coverage_test.go), [Operand names](../../../tools/cmd/plan/file_operands_test.go), [Baseline growth](../../../tools/cmd/plan/limits_gaps.go), partial: a reviewer checks each new name in the lists |
| K04 | Publish through the physical parent after a symlink | [Direct handler tests](../contract/direct-handler-tests.md) | [Linked output](../../../sdk/providertest/linked.go), [Linked test](../../../sdk/providertest/linked_test.go) |
| K05 | A private umask limits new files and folders | [Direct handler tests](../contract/direct-handler-tests.md) | [Permissions](../../../sdk/providertest/private.go), [Permissions test](../../../sdk/providertest/private_test.go) |
| K06 | Reject a successful tool response missing required results | [Direct handler tests](../contract/direct-handler-tests.md) | [Results](../../../sdk/providertest/results.go), [Results test](../../../sdk/providertest/results_test.go) |
| K07 | Bind only the programs that the command declares | [Direct handler tests](../contract/direct-handler-tests.md) | [Binding](../../../sdk/internal/programs/programs.go), [tests](../../../sdk/providertest/binding_test.go) |
| K08 | Distinguish known tool errors from unknown failures | [Direct handler tests](../contract/direct-handler-tests.md) | [Diagnostics](../../../sdk/providertest/diagnostic.go), [Diagnostics test](../../../sdk/providertest/diagnostic_test.go) |

[kit]: ../../../sdk/providertest/providertest.go
[kit-build]: ../../../sdk/providertest/build.go
[kit-refuses]: ../../../sdk/providertest/refuses.go
[kit-refuses-test]: ../../../sdk/providertest/refuses_test.go
[kit-cancels]: ../../../sdk/providertest/cancels.go
[kit-cancels-test]: ../../../sdk/providertest/cancels_test.go
[fake]: ../../../sdk/providertest/fake/main.go
[kit-test]: ../../../sdk/providertest/providertest_test.go
[links]: ../../../sdk/providertest/links.go
[examples-test]: ../../../sdk/providertest/examples_test.go
[kit-scenario]: ../../../sdk/providertest/scenario.go
[calls-test]: ../../../sdk/providertest/calls_test.go
[answer-schema]: ../../../sdk/providertest/answer_schema.go
[paired-test]: ../../../sdk/providertest/paired_test.go
[protect-test]: ../../../sdk/providertest/protect_test.go
[isolation-test]: ../../../sdk/providertest/isolation_test.go
[kit-install-test]: ../../../sdk/providertest/install_test.go
[golangci]: ../../../.golangci.yml
