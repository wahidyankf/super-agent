---
name: >-
  repo-rules-maker
description: >-
  Creates repository rules and conventions in repo-governance/ directories. Documents standards, patterns, and quality
  requirements.
when_to_use: >-
  Use when creating durable repository rules or conventions after their ownership and scope are settled.
tier: >-
  plan
capabilities:
  - repository-read
  - repository-write
---

# Repository Governance Maker Agent

## Agent Metadata

- **Role**: Maker (blue)

Create repository rules and conventions.

## Reference

- Skills: `docs-applying-content-quality`, `repo-understanding-repository-architecture` (see frontmatter)

## Workflow

Document standards following convention structure (Purpose, Standards, Examples, Validation).

## Reference Documentation

**Project Guidance**:

- [CLAUDE.md](../CLAUDE.md) - Primary guidance
- [Repository Governance Architecture](../repo-governance/README.md)

**Related Agents**:

- `rules-checker` - Validates rules created by this maker
- `rules-fixer` - Fixes rule violations

**Related Conventions**:

- [AI Agents Convention](../repo-governance/development/agents/README.md)
