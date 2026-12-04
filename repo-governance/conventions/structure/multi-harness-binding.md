---
description: >-
  Keeps one canonical definition for each agent and skill and generates each harness's adapter from it, so that no
  harness copy is edited by hand.
when_to_use: >-
  Use when adding or changing an agent, a skill, or a harness binding, or when two harnesses disagree about the same
  agent.
---

# Multi-Harness Binding

A harness is a coding-agent runtime that reads its own configuration format. super-agent works with several harnesses,
so one agent definition must serve all of them without drift.

## Canonical Sources

- Each agent is defined once, in `agents/<name>.md`. Its front matter holds the name, the description, the tier, the
  capabilities, and the constraints.
- Each skill is defined once, in `.agents/skills/<name>/SKILL.md`.
- Hand-author only these canonical files. Every harness adapter is generated from them.

## Portable Vocabulary

Capabilities and constraints use a shared vocabulary:

- capabilities: `repository-read`, `repository-write`, `shell`, `network`, and `subagent`;
- constraints: `read-only`, `no-edit`, `no-glob`, `no-read`, and `no-write`.

Each harness profile in `repo-config.yml` maps these names to its own tool names. A capability that a harness cannot
express fails the check. It is never dropped silently.

## Tiers

Each agent names one tier: `ultra`, `plan`, `execution`, or `fast`. `repo-config.yml` maps each tier to a model and an
effort for each harness. A harness with no mapping for a tier emits nothing for that tier and says so. It never guesses
a model, because a guess frozen into an adapter outlives the reason for it.

## Adapters

Each adapter carries a short route line. The route tells the harness to read the canonical file at its repository path,
and to stop and report if the file cannot be read. The route text is the same for every harness.

Adapters are generated and never edited by hand. A change to an agent or a skill touches the canonical file, and the
generator updates the adapters. Skill adapters and the instruction adapter are committed, in the same change. Agent
adapters are not.

## Machine-Local Agent Adapters

Every agent adapter, with the catalog and provenance record beside it, is generated on each machine and ignored by Git,
so each person can bind their own models. A fresh clone holds none. Generate them with:

```text
./hippo run --class ephemeral --resource-tier standard --disk-path . -- ./rhino harness adapters generate
```

A checkout that takes the change which untracked them loses its tracked copies on that pull, so it generates again.
Nothing that must work on a fresh clone, such as a link, a gate, or a test, may depend on an agent adapter.

### Local Override

A person may bind another model or effort in `repo-config.local.yml`, which Git ignores. The tracked
`repo-config.local.example.yml`, with made-up names only, shows its shape. It may set `agent_tiers.<tier>` and
`agents.<name>`. Capabilities, constraints, dispatch lists, profiles, and gates stay committed. A linked worktree without
its own file reads the primary checkout's file, which only its owner may write (`chmod go-w`). Without the file, the
committed values apply.

### Never Committed

`.gitignore` lists the local files and every agent adapter folder. A forced add passes an ignore entry, so
`scripts/check-tracked-paths.sh` judges every path in the Git index against `environment.staged` in `repo-config.yml`,
before a commit and in the pull-request gate.

### Generation Hooks

One script, `scripts/generate-local-adapters.sh`, generates this machine's agent adapters after a merge, a branch
checkout, a dependency install, and a harness session start. It never fails or stalls its caller: it holds one HIPPO
boundary, waits at most 75 seconds, prints one warning on failure, exits `0`, and does nothing in CI. A Git hook does
nothing when the checked-out revision has no script. A script that creates a worktree for a release or deploy must keep
the hook from generating there. [Harness bindings](../../../docs/reference/harness-bindings.md) lists each binding.
Enforcement: the `local-adapters-tests` gate.

### Honest Gaps

A profile that cannot give a grant or a constraint declares it unsupported, and the agents that need it are not rendered
for that profile. The `pi` profile has no web access, so each run names the agents it leaves out. Pi has no built-in
subagents, so a generated `.pi/agents/` file proves nothing about discovery.

Pi loads `.pi/extensions/agent-policy.js`, which refuses a call that reaches a protected path. It loads only in a trusted
project, from the directory Pi starts in. No harness binding here enforces the HIPPO boundary. Enforcement: the
`pi-agent-policy-tests` gate.

## Parity

A parity check compares every committed adapter with its canonical file and fails on drift. It also checks the tracked
example and refuses a tracked agent adapter or local file. It does not judge the agent adapters on one machine. The
check runs in the quality gates before merge. When a harness or a shared rule changes, the rules propagation workflow
applies the change to every binding it affects.

## Adding a Harness

1. Add a profile to `repo-config.yml`, with its adapter paths, its tool mappings, its tier mappings, and the fields a
   local override may set.
2. Ignore its agent adapter folder and add it to the staged-path guard.
3. Generate the adapters and run the parity check.
4. Record in the hand-off any capability that the harness cannot express.

The rules for changing shared rules across bindings are in [Rules
Propagation](../../workflows/quality/rules-propagation.md).
