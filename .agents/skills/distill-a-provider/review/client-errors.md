# Client and errors

Follow these checks as part of the [provider review](../review.md).

## 2. One client

- **No call outside the client.** Run `rg -n 'net/http|exec\.Command|sdk/(wrap|runner)|fetch\(|HttpClient|ChildProcess|child_process|Command\.make' $P --glob '!<client>'`. Expect no hit
- **The client is complete.** Read the client. Expect a client generated from the OpenAPI document of `$P/intake.toml`, or one function per `command` and `internal` row that is `implemented` or `tested`
- **Answers are typed.** Read the decoding of each answer. Expect a typed value, and `RUNTIME` for a missing or malformed field. Run `rg -n 'as unknown as|as any|: any\b' $P`. Expect no hit

## 3. Errors

- **The map lives in the client.** Run `rg -n 'StatusCode|\.status\b|[Ee]xit[Cc]ode|[Ss]tderr' $P --glob '!<client>'`. Expect no hit outside the tests
- **No match on free text at a call site.** Run `rg -n 'strings\.(Contains|HasPrefix|HasSuffix|EqualFold)\(|regexp\.|\.includes\(|\.match\(|RegExp|startsWith\(' $P`. Expect error matches only in the one table of stderr patterns in the client
- **Refusal codes match the contract.** Read refusal paths, their tests, and the [error code contract](../../../../docs/north-star/contract/error-codes.md). Expect each refusal code and its exit to match the meaning that the contract gives. Quote in the report the contract text for each core code, and for the exit of each own code. For `USAGE_INVALID`, read also [dispatch](../../../../docs/north-star/contract/dispatch.md) and [wrapped programs](../../../../docs/north-star/contract/wrap.md). Dispatch assigns it to an extra argument. For an invalid input of a wrapped program, expect `USAGE_INVALID` or an own code with exit 2. [Exit 1](../../../../docs/north-star/contract/exit-codes.md) means that work may be partial. Read each refusal of an invalid argument, flag or input by the preparation, also in a dry run. Expect its code to map to an exit other than 1. Where the contract or the spec of the provider assigns distinct codes to causes, expect those codes for each cause. Expect different codes for refusals that ask the caller for different fixes, such as an invalid input and an occupied output. The exception is two refusals that the contract assigns to one core code. Agents branch on the code, as [output](../../../../docs/north-star/contract/output.md) defines
- **No exit passes through.** Read the exit mapping of the client. Expect a last branch that answers `RUNTIME` with exit 1
- **Each map row has evidence.** Read the error map. Expect each row to cite an intake fact or a live test
- **Each cited fact holds.** For each intake fact that the client or the error map uses, open its source at its revision. Expect the statement there. An `inference` on the shape of an answer needs a live test first
- **Each own code is declared and tested.** Run `rg -o '<TOOL>_[A-Z0-9_]+' $P | sort -u`, with the uppercase name of the tool. Trace named constants to their values and the test cases that assert them. Expect the same set in the code, in `[[errors]]` or `[[warnings]]` of the manifest, and in the tests
- **Exit 75 keeps retry safety.** Run `rg -n -i '\b75\b|temporary' $P`. Expect each hit to prove that no paid request started, and that each effect is safe to repeat
