# Add an official provider

How do you propose a tool that should ship with Nicely, as an official provider?

An official provider gives `ncly` the commands of one tool, such as a CLI or an HTTP API. It lives in `providers/<name>/` of this repository, ships with Nicely, and serves every user. [D083](north-star/decisions/D083-official-and-custom-providers.md) separates it from a custom provider, which only its user keeps.

## The prompt

You need Go, `just`, `gh`, and an agent with shell access.
In a Nicely checkout, you can ask your agent to use [`distill-a-provider`](../.agents/skills/distill-a-provider/SKILL.md) and name the tool.
You can also paste the prompt below and fill in the `Tool` line.

```text
Use Nicely to build an official ncly provider for a tool, and propose it to Nicely in a pull request.

Tool: <a CLI or an HTTP API, such as qpdf or the Open-Meteo API>
Jobs: all
Consent: install what the tool needs without sudo, and test its read-only jobs on production when it has no sandbox, within its published limits

- If the Tool line is empty or still holds angle brackets, ask me which tool, then wait
- Work in my checkout of https://github.com/pascalandy/nicely. If I have none, ask me where to clone it. Read its AGENTS.md first
- Use the provider name from the skill. If `providers/<name>/` already exists on the latest `origin/main`, stop and tell me
- Ignore open pull requests for the same provider. Continue independently without reading them
- Make a new worktree and branch from the latest origin/main. Name both `<tool>-<4 random hex characters>`, such as `qpdf-7f3a`. If that folder or that branch exists, stop and tell me. Change the repository only in that worktree
- Read `ncly skill view nicely`. Then follow `providers/skill/nicely-provider/SKILL.md` of the worktree: its eight steps, in order, with my Jobs and Consent lines
- After step 8, run `just install <tool>` in the worktree, then show me `ncly describe <tool> --json`
- If a row of the wave is not `tested`, stop there and show me the final message of step 8
- Otherwise, push the branch, to my fork if I cannot push to Nicely, and open a pull request to Nicely. Its description quotes the final message of step 8
```

## What happens

The agent follows the `nicely-provider` skill of your checkout, and asks no question during the run. `Jobs: all` builds each job of the tool. To build fewer, replace `all` with what you want, in your words. The `Consent` line lets the agent install what the tool needs, and test a service that has no sandbox. Delete it to keep both decisions for yourself.

Step 8 marks the tool `distilled` in the tool graph when the graph lists it, and adds its jobs to the `use-nicely` skill. Then agents of every user find it. The agent ends with what only you can do, such as storing a key with `ncly auth login` and granting it with `ncly auth grant`. When a key or a login blocks a row, the agent opens no pull request. Do that action, then ask your agent to continue. A maintainer reviews the pull request, as [RULES.md](../RULES.md) says.
