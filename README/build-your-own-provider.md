# Build your own provider

A provider gives `ncly` the commands of one tool, such as a CLI or an HTTP API. You can build your own in a checkout of this repository, with Go, `just`, and an agent that has a shell. Paste this prompt into your agent, then fill in its Tool line:

```text
Use Nicely to build my own ncly provider for a tool.

Tool: <a CLI or an HTTP API, such as qpdf or the Open-Meteo API>

- If the Tool line is empty or still holds angle brackets, ask me which tool, then wait
- Work in my checkout of https://github.com/pascalandy/nicely. If I have none, ask me where to clone it. Read its AGENTS.md first
- If the latest origin/main already holds `providers/<tool>/`, stop and tell me: that provider exists
- Make a new worktree and branch from the latest origin/main, named after the tool. If that folder or that branch exists, stop and tell me. Change the repository only in that worktree
- Read `ncly skill view nicely`. Then follow `providers/skill/nicely-provider/SKILL.md` of the worktree: its eight steps, in order
- After step 8, run `just install <tool>` in the worktree, then show me `ncly describe <tool> --json`. Open a pull request to Nicely only if I ask
```

The agent follows the `nicely-provider` skill of your checkout. It asks you for access to the tool, and for the jobs to build first. You store each key with `ncly auth`, never in the chat. Its tests never use production, unless the tool has no sandbox and you agree. The provider stays on your branch. To get a newer Nicely, rebase that branch, then run `just install <tool>` again.
