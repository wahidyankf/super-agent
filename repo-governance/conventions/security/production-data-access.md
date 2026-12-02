---
description: >-
  Forbids agents from directly connecting to, querying, inspecting, or changing a production database or other
  production data store, and states the only output an agent may give for production data.
when_to_use: >-
  Use before any task in which an agent would directly read, inspect, or change data in a production store, including a
  read-only query, a script, or a database tool.
---

# Production Data Access

An agent never connects to, queries, inspects, or changes a production database or other production data store
directly. This holds for a read-only query too, and for these routes: a direct connection, a client command-line tool,
an ORM, a script, or an MCP or database tool.

## Why

An agent can be wrong, and a production store holds data that cannot be rebuilt. A human who reads the query before
running it is the only check that is certain to happen.

## Rules

1. For production, the only output an agent gives is the query or command text, plus one line that says what it does
   and what result to paste back.
2. A human reviews that text and runs it by hand. The agent works from the pasted result.
3. Local, test, and agent-created ephemeral databases are not production. An agent may use them freely.
4. When it is unclear whether a store is production, treat it as production.
5. A task that needs production data asks the owner for the result of a query. It does not ask for access.

## Not Covered

This rule limits only an agent's direct access to a production database or data store. It does not cover release or
deploy tooling the user has authorized (including its migration and convergence steps), health, readiness, and revision
probes, or local data such as a vault, local files, and local, test, and agent-created ephemeral databases.

## Enforcement

Review checks for this rule. A violation is any agent-run command or tool call that opens a direct connection to a
production store. The rule is followed when the transcript shows query text handed to the human and no direct
connection. No gate checks it automatically, because a gate cannot tell a production store from a local one by its
connection string alone.

Credentials for a production store follow [No Secrets in Tracked Files](no-secrets-in-tracked-files.md) and [Agent
Environment-File Access](agent-env-file-access.md).
