---
title: Public data policy
description: Why the repository is public, which data never enters it, and what to do if something leaks.
category: explanation
tags:
  - explanation
  - security
  - policy
---

# Public data policy

The super-agent repository is public on GitHub. Everything it publishes is visible to anyone: file contents, file
names, commit messages, branch and tag names, release notes, and release assets. This page explains what stays out.

## Why the repository is public

The code is MIT-licensed and published so that others can read it, use it, and check its releases. A public repository
has one cost. Every byte becomes public, so the rules below apply to everything the repository holds, including
history and release assets. The policy applies to file content, file and branch names, commit messages, history, and
release assets alike.

## Forbidden categories

Never publish any of the following. The list names categories only, so the policy holds without repeating any value.

- **Secrets.** Tokens, API keys, passwords, session values, private keys, the values of any `.env*` file, and
  connection strings that carry credentials. Only `.env.example` is tracked, and its values stay empty.
- **Real catalogs and connector specs.** Your own catalog of sources, any `sources.yml`, and any connector spec
  written for your accounts. Examples live only under `examples/`, and they use synthetic data.
- **Names of real organisations and people.** Employers, customers, tenants, groups, and private projects or
  repositories, and any personal data about a real person.
- **Network and host details.** Real host names, internal domain names, private network or local network addresses,
  device names, and the names of your own machines.
- **Personal paths and accounts.** Absolute paths under a home directory, usernames, and account identifiers.
- **Work and personal data.** Real catalogs, source lists, issue keys, records, messages, and documents from any real
  system.
- **Contact details.** Personal e-mail addresses and phone numbers. Commit author and committer identity is outside
  this list; see [AGENTS.md](../../AGENTS.md#safety).

## Commit metadata

Commit author and committer metadata use the configured git identity. This is an owner decision. The identity can
include an e-mail address, and that address becomes public with each commit. No other category on this page is
relaxed. Automation never sets or changes git identity or git config.

## Synthetic data only

Fixtures, tests, documentation, and logs use values that nobody could mistake for real. Use the reserved example
domain names from [RFC 2606](https://www.rfc-editor.org/rfc/rfc2606), an `example.test` host name, placeholder names
that begin with `EXAMPLE_`, and invented people and organisations. Write examples with placeholders, such as
`<private-host>` for a host name, `EXAMPLE_OUTLINE_API_KEY` for a variable name, and `<api-token>` for a value. A
placeholder must not hide what the example means. A value copied from a real system is not synthetic, however it is
disguised. If the example cannot work without real data, it does not belong in a public repository.

## How the rules are checked

Three screens run before anything leaves the machine:

- the leak scan over the staged tree, before every commit and push;
- the leak scan over the full diff, on every pull request; and
- the leak scan over the whole history and every release asset, at release time.

- The `public-safety-tree` gate screens the tracked tree and its file names.
- The `public-safety-range` gate screens each commit in a pushed or pull-request range, one commit at a time.
- The `public-safety-commit-message` gate screens commit messages.
- The scans look for shapes such as home-directory paths, private address ranges, internal host-name suffixes, and
  credential-shaped values.
- Release notes and assets are screened before they are published.
- The scan reports the file, the rule, and the location. It never reports the matched value.
- A scan that cannot run blocks publication, because a screen that did not run passed nothing.
- The only literals the scan accepts are the detection patterns in `scripts/public-safety/`. Those patterns find
  leaks; they are not leaks. Nothing else is excepted.

A screen matches shapes, so a person reads each change before commit as well. The gates are listed in [Quality
gates](../reference/quality-gates.md), and the scripts are described in [Scripts
overview](../reference/scripts-overview.md).

## If something leaks

Stop pushing, and tell the repository's owner at once. Treat the value as exposed: rotate it first, then remove it
from every reachable ref. A value that reached the public history needs a history rewrite to remove it, and copies
that were already cloned or scraped keep the value. Record the commit, the path, and the rule that caught it, never
the value.
