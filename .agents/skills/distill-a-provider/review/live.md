# Live tests

Follow these checks as part of the [provider review](../review.md).

## 8. Live tests

- **Offline tests actually execute.** Unset `NCLY_TEST_TARGET` and `NCLY_DISTILL_LIVE`. Run `go test -v -count=1 ./$P/...` with and without each required program on `PATH`. Expect `provider.Check` to run and all [offline tests](../rules.md#tests) to pass both times. For each own error code, read the exact case and confirm it passed twice without a skip. For a shared table, trace each row to its expected code and exit. `providertest.Refuses` checks both handler modes. Verify process exits separately in scenarios that claim them
- **Results match the promised content.** For file conversions, inspect the assertion against a known input. Check the decoded result for lossless output. Reject checks that only confirm file existence or size
- **Each tested row has its own evidence.** For each `tested` row, verify its assertion ID, receipt and cleanup on this build. Expect each assertion of `$P/live.json` to show its job. Require a passing result per job and a second page for paging. Reject skips
- **Each failure path asserts a code.** Read each failure test. Expect one code and one exit, never a list of accepted codes
- **Each assertion can fail.** Run `rg -n 'toBeDefined\(\)|toBeTruthy\(\)|expect\.anything|\|\| true|^\s+return;?$'` on the tests. Expect each hit to check a real value, and no return before the assertions
- **Each wait is bounded.** Run `rg -n -i 'retry|backoff|poll|Schedule\.|for \{|while \(true\)|setInterval' $P`. Expect each wait and each test within the limits of `.agents/skills/distill-a-provider/rules.md`
- **The checks stay offline.** Unset both `NCLY_TEST_TARGET` and `NCLY_DISTILL_LIVE`. Run `just check`. Expect it to pass without a live test
- **The live tests pass.** Check each test and its effects first. Block prefix sweeps. Use an empty owned local target. Map frozen jobs to exact authorized test names. Run `NCLY_TEST_TARGET=<target> NCLY_DISTILL_LIVE=1 go test ./providers/<tool>/... -run '^(<approved-ids>)$' -count=1 -v`, under `fnox exec` when the keys live in fnox. Count passes, failures and skips. Reject missing tests. Raw tests earn no credit
- **The test target is clean.** After your own live run, list the test target. Expect an empty target and unchanged siblings. For a run outside your session, expect `Clean: true` in each current receipt
- **Each blocked row is real.** Expect the `last_failure` of each `blocked` row to name the missing access or sandbox, or the exact error after the fix rounds of step 6
