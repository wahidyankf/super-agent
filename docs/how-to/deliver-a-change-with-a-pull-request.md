---
title: Deliver a change with a pull request
description: How to deliver one change through a worktree, a pull request, CI polling, a squash merge, and cleanup.
category: how-to
tags:
  - how-to
  - delivery
  - git
---

# Deliver a change with a pull request

Every change after the bootstrap commit goes through a pull request from a worktree. The bootstrap commit is the only
direct commit to `main`. One task has one branch, one worktree, and one pull request.

## 1. Create the worktree

Create the worktree only at `worktrees/<task>` inside this repository. Never create one in a sibling directory.

```sh
git worktree add worktrees/<task> -b <branch> main
```

The `worktrees/` folder is ignored by Git, so a checkout there is never committed. Do the rest of the work inside the
worktree.

A new worktree is a fresh checkout of the branch it names. Create it from an up-to-date `main`, and read the task's
plan or request before you change anything. Never change the directory of a session that is bound to a worktree.

## 2. Make the change

Build each change test-first, as [AGENTS.md](../../AGENTS.md#specifications-and-testing) requires. Keep the change
focused on one purpose, and keep each commit to one topic. Run the gates before you commit. See [Run the quality
gates](./run-the-quality-gates.md).

## 3. Commit

- Stage only the files you mean to commit. Check with `git status` first.
- Use Conventional Commits: a lowercase type, an imperative subject, and no trailing period. Example: `docs: add
  explanation pages`.
- Use the configured git identity. Never set or change git identity or git config.
- The commit-msg hook checks the message. The pre-commit hook formats the staged files and refuses a secret or
  machine-local path in the index. It can reformat the files. Review those changes and commit again if it changed
  anything. The pre-push hook screens the pushed range for leaks. Every other gate runs on the pull request.

## 4. Push and open the pull request

```sh
git push -u origin <branch>
gh pr create --base main --head <branch> --title "<conventional title>" --body "<what changed and why>"
```

The leak scan runs over the title and body as well. Give the pull request a body that states the change, the checks
run, and the open questions.

## 5. Wait for CI, polling every two minutes

Check the pull request every two minutes:

```sh
gh pr checks <number>
```

Do not use `gh run watch`, because it blocks the session and hides the state that a later decision needs. Before
polling, run the full pull-request gate locally through HIPPO and RHINO. Stop polling when every check has finished.

## 6. Merge only when every condition holds

Squash-merge into `main` only when all of these hold:

1. The `quality-gate` check is green on the current head. It is the one aggregate job of the pull-request workflow, and
   it needs every other job.
2. The branch is up to date with `main`, and every review conversation is resolved. Required status checks on `main` are
   strict, so a branch that is behind `main` cannot merge.
3. The leak review of that head passed. The `public-safety-tree` and `public-safety-range` gates pass over the tree and
   the full diff.
4. The RHINO gate passes for the `pull-request` surface.

**Pipeline outage:** a run that is missing, cancelled, or failing because the CI service itself is down is not a pass.
Check the service status, record what you saw, wait, and rerun. Never bypass the required check. A failure that persists
across unrelated changes is a defect to fix, not an outage.

```sh
gh pr merge <number> --squash
```

Report every merge to the repository owner with the pull request number, the commit, and the checks that passed.

Branch protection on `main` is planned for after the first pull request merges. Until it is enabled, these conditions
are followed by convention.

## 7. Clean up after the merge

```sh
git worktree remove worktrees/<task>
git branch -D <branch>
```

A squash merge does not mark the branch as merged, so `git branch -d` refuses to delete it. Confirm that the pull
request merged, then use `-D`. Also remove any scratch files the task left under `local-tmp/`. Delete the remote task
branch too when the merge did not delete it, and prune the stale remote references with `git remote prune origin`.

## Refusals

- Never force-push to `main`, and never rewrite published history to hide a leak. A leak follows the [public data
  policy](../explanation/public-data-policy.md#if-something-leaks).
- Never merge a pull request that another person has marked as not ready, until that mark is resolved.
- Never use a command that changes the git identity or configuration to get a commit through.
