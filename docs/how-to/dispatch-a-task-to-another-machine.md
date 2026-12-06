---
title: Dispatch a task to another machine
description: How to run compute on a machine you control, following the remote-dispatch rule and its refusal path.
category: how-to
tags:
  - how-to
  - remote-dispatch
  - resources
---

# Dispatch a task to another machine

Use this guide to run compute on another machine that you control. The rule is in the [remote dispatch
module](../../repo-governance/development/practice/resource-aware-development/remote-dispatch.md), which sits inside
[resource-aware development](../../repo-governance/development/practice/resource-aware-development.md). This guide
lists the steps in order. The rule decides whether a dispatch is allowed.

## Keep your machines out of the repository

Targets are listed in this machine's [local agent
context](../../repo-governance/conventions/structure/local-agent-context.md), the ignored file
`agent-context.local.yml`. Copy `agent-context.local.example.yml` to start it, and add each machine you control under
`machines`. Never commit the file or copy a host name, an address, an alias, or a path from it.

## Steps

1. **Read the listing.** Run `./rhino context list` and take the target from its `machines`. Do not dispatch when it
   prints `context: none` or `machines: none`, or when it exits non-zero because the file is invalid or the command is
   unavailable. Record the refusal, and start no session, worktree, artifact, or compute on any target. Never choose the
   entry reported as `self`.
2. **Check the local reading.** Run `./hippo status` on the local machine. Dispatch only when the most recent local
   reading is non-normal, and record that reading.
3. **Check the target.** Immediately before any remote work, query the target. Its reading must be normal.
4. **Write the dispatch record.** Before remote work starts, write one record that names the dispatch and lists what
   the dispatch will create.
5. **Run exactly one HIPPO boundary, on the target.** Do not wrap the SSH command in a local HIPPO boundary. Do not
   nest a second boundary inside the first.
6. **Tear down.** Remove each artifact the task creates on the target once the step that needed it ends. At a
   handoff, the target holds only the task worktree and its installed dependencies. After the work ends, remove the
   worktree and its branch. The dispatch note lists the target's `/var/tmp` entries, `git worktree list`, containers,
   and disk use before the first remote step and after teardown. Never remove what existed before the task or what
   another session made, unless the owner authorized it. If something remains, report what it is and why.
7. **Delete the record last.** Delete the dispatch record only after teardown is verified, the dispatch note
   holds the after-teardown listing, and nothing it lists remains.

Count each dispatch-created worktree toward the per-repository and global worktree caps. A dispatch waits, or moves
to another eligible machine, when the cap is full.

Never clean up state on a target by age alone. Remove state only when the task created it or the owner
authorized its removal, and only after you confirm, on the target, that no live session or process uses it.

## If something goes wrong

A refusal is a correct outcome: a missing, empty, or invalid listing stops the dispatch. The `remote-dispatch-refusal`
gate checks that the rule keeps each refusal case. See [Quality gates](../reference/quality-gates.md).
