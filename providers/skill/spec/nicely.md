# The nicely skill

`ncly` bundles four skills that teach an agent to operate Nicely. `nicely` holds what every call needs, and names when to read each topic skill:

| Skill | Teaches | Read |
|---|---|---|
| `nicely` | The variables, `ncly describe`, dry run first, codes, exit codes, `next`, doctor, the shell timeout, and provider skills. On exit 78, it sends `PREREQ_MISSING` to `nicely-providers`, and relays the rest to the human | Before any `ncly` call |
| `nicely-auth` | `ncly auth`, and the rule to relay a missing key or grant to the human | For a key or a grant |
| `nicely-runs` | Run IDs, `ncly run`, and recovery after a lost answer | Before a recorded command |
| `nicely-providers` | The install at a tag, the install of a missing prerequisite once the user agrees, the two ways to build, and the removal | To install, build, or remove one, or on `PREREQ_MISSING` |

Official provider distillation belongs to contributors working inside a Nicely checkout, so it lives in the repository skill [distill-a-provider](../../../.agents/skills/distill-a-provider/SKILL.md) rather than inside the `ncly` binary.
Its companion checklist [review.md](../../../.agents/skills/distill-a-provider/review.md) and rules sit beside it in `.agents/skills/distill-a-provider/`.
[D077](../../../docs/explanation/decisions/D077-grade-the-chosen-wave.md) and [D078](../../../docs/explanation/decisions/D078-install-with-consent.md) hold the decisions behind them.
A test fails when the repository skill names a file that the checkout lacks.

A bundled skill has no folder for a relative link, so each topic is a skill of its own. One line in an agent's instructions points to `nicely`: `When asked to use nicely, run ncly skill view nicely`. The first example of `ncly --help` names it too. A skill of `[skill] paths` that takes a bundled name wins over it, with `SKILL_SHADOWED`.

The skills teach only what the release that ships them can do. Each item that adds a core or skill command adds its lines to the skill of its topic. `nicely-providers` quotes the install rule of [Release and install](../../../docs/reference/contract/providers.md#release-and-install). Explicit resume remains in [COR-621](../../../docs/reference/ideas.md#core-ideas). A skill writes each command in a code span, such as `ncly skill list`, so that a test reads it. A test fails when a bundled skill names an `ncly` command, or an error or warning code, that this `ncly` lacks. Each holds at most 60 lines, and `nicely` at most 2,000 bytes, because an agent reads it before every call.

Every external provider ships a skill named after its slug.
An agent reads `ncly skill view <slug>` for a provider root that it finds through describe. The `skill` provider ships no skill named `skill`: the bundled skills teach core and the skill domain together.

Links in the bundled `nicely-providers` skill use the running `ncly` release tag.
A development build uses `main`, including a build from a Go pseudo-version.
