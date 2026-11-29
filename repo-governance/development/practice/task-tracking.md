---
description: >-
  Requires a granular task list at the start of every multi-step task, updated as each item resolves, so that progress
  stays visible and no item is dropped silently. It also limits the steps handed to the user to those only the user can
  do.
when_to_use: >-
  Use at the start of any task with more than one step, each time an item changes state, and before an agent lists,
  asks for, or hands the user a step.
---

# Task Tracking

A task with several steps is tracked as a list. The list is written before the work starts, and it is kept current as
each item resolves. A reader can see at any moment what is done, what is running, and what is blocked.

## Rules

1. **Write the list first.** Split the task into items small enough that each has one check that proves it done. Write
   them before the first change.
2. **One item in progress.** Mark an item in progress only when it is the one being worked on. Finish or block it before
   starting the next.
3. **Resolve each item.** An item ends as done, as blocked with the reason and the owner, or as dropped with the reason.
   It is never left in an unknown state.
4. **Add items as they appear.** A new step that the work reveals is added to the list at once, not kept in memory.
5. **Keep the list true.** When the plan changes, the list changes with it in the same step.

## Blocked Items

A blocked item names the decision or the fact that it waits for, and the person or role that can supply it. The task
moves on to an item it can finish, when one exists. A task that is blocked on every item stops and reports.

## Steps for the User

Before an agent lists, asks for, or hands the user a step, in a status update, a final message, or a list of blockers,
it checks two things:

1. Whether the user has already decided or approved the step, in the conversation, an approved plan, or a recorded
   decision.
2. Whether the agent can do the step with its own access and tools.

The agent hands over only a step that needs the user's own access, presence, or a new decision, and it names that need.
A step the user already approved, or one the agent can do itself, the agent does, and never lists as the user's.

An approval that a rule reserves to the owner stays with the owner, even when an earlier message seems to cover it. Two
examples are the version and tag of a [release](../../workflows/maintenance/release.md), and the owner's own setting
of a real environment value under [agent environment-file access](../../conventions/security/agent-env-file-access.md).

**Enforcement: unenforced by decision**, because no gate can read a conversation. Review compares each listed step with
the recorded decisions and with the agent's tools.

## Hand-off

The hand-off report shows the final state of the list: each item with its result, and each blocked or dropped item with
its reason. Each step listed to the user carries its reason, as [Steps for the User](#steps-for-the-user) requires.
A list that was not kept current fails the hand-off, because the report would describe work that no longer matches the
record.

## Scope

The list lives in the task's own record: the plan, the pull request description, or the session. It is not a substitute
for the checks, and it is never marked done before its check passes.
