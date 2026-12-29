# Plans

Plans record planned work on super-agent: ideas, work waiting to start, work in progress, and finished work. Plans are
not product documentation. Product documentation lives under [docs](../docs/README.md).

No plan is open today.

## Find the right stage

- [`ideas/`](./ideas/) holds short, promotable idea briefs. Each idea is one `<slug>.md` file.
- [`backlog/`](./backlog/) holds full plans that are ready to start but have not started.
- [`in-progress/`](./in-progress/) holds plans that are being delivered now.
- [`done/`](./done/) holds finished plans, kept as the record of what was decided and delivered.

An idea moves to `backlog/` as a full plan when its open questions are settled. A plan moves to `in-progress/` when
its work starts, and to `done/` when its last check passes. A plan that is abandoned records why in its own text
before it moves to `done/`. The folders are created by the first plan that needs them.

## When a plan may be written

A plan is written only when the owner asks for one. The plan mode of a coding tool does not count as that request.
Without the request, the work is described in the reply or in the pull request.

## Required content

Each plan states these five parts, in this order:

1. **Goal:** one paragraph that names the outcome.
2. **Scope:** what is in and what is out.
3. **Steps:** an ordered list, where each step names its check.
4. **Decisions:** open questions, with the owner's answer when one exists.
5. **Evidence:** where the results of each check are recorded.

## Rules

- A plan links to the specs and docs it depends on. It does not copy their text.
- A plan that stops matching the code is updated or closed. It is never left to drift.
- A plan names no private value and uses repository-relative paths, as the [public data
  policy](../docs/explanation/public-data-policy.md) requires.
- A plan carries no time estimate.
- A step check that asks for past proof that can no longer be produced records an observation of current behaviour
  instead.

## How delivery works

Work is delivered with worktree-to-PR. One worktree and one branch produce one pull request. See [Deliver a change
with a pull request](../docs/how-to/deliver-a-change-with-a-pull-request.md).

Plans are public. They follow the [public data policy](../docs/explanation/public-data-policy.md) in full, so they
hold no machine-specific value, secret, or private name.
