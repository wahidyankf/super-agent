---
title: "ADR 006: Outline attachments"
description: Decides how retriever downloads an Outline attachment and uploads a file as one, with the spec engine closed.
category: explanation
tags:
  - explanation
  - decision
---

# ADR 006: Outline attachments

**Status:** proposed, on the branch `feat/outline-attachments`. The owner has not accepted this record yet. It adds
two commands, `outline attachments get` and `outline attachments upload`, and it keeps the spec engine closed, as [ADR
002](./002-spec-language-extensions.md) requires.

## Context

An Outline wiki stores files as attachments. Before this record, retriever could read documents but could not move a
file between the wiki and a local folder. A download needs two requests: the attachment is looked up, and the API
answers with a redirect to the file. An upload needs two requests as well: the attachment is created, and the file is
sent as a multipart form to the upload address that the create reply names. Both flows touch the network and the local
disk, and both can carry the API key, so they need the care that the outbound adapters of the app already take.

The spec engine of [ADR 002](./002-spec-language-extensions.md) has a closed list of extensions. A multipart upload
and a redirect followed to a file are not on that list, and adding them would need a new decision. The endpoint shapes
of the Outline attachment routes are not verified against a live server in this change. The stub of the test kit
answers the shapes that the implementation reads, so a live check is still needed before release.

## Options considered

- **Extend the engine** with a multipart step and a redirect step. Rejected. It reopens the closed list of ADR 002,
  and the engine has no place for local files.
- **A new port and an outbound adapter** (chosen). The contract gains attachment ports. The runtime gains two use
  cases. The CLI gains two commands. A new outbound adapter carries the HTTP flows, and the host adapter carries the
  local disk.
- **Put the HTTP flows in the host adapter.** Rejected. The host adapter serves every source, and a protocol for one
  source would mix its URL rules with the disk and the clock.
- **Follow the download redirect with the HTTP client.** Rejected. A redirect can name any host, and the API key would
  follow it.
- **Expose both commands as MCP tools.** Rejected for now. A download writes a file on the server host, and an upload
  reads a local path that an MCP client names. Neither command has a catalog row, and the MCP server builds its tools
  from the catalog, so a tool would be hand-written.

## Decision

- **D22. Two commands.** `retriever outline attachments get <attachmentId> --out <path>` downloads one attachment to
  the file named by `--out`. `retriever outline attachments upload <file> --document-id <uuid> --source <id>` creates
  an attachment of a document and sends the file to it once. Both take `--source` as the other commands do.
- **D23. Read-only mode.** `RETRIEVER_READ_ONLY` refuses the upload, as it refuses every change, with
  `retriever.outline.read_only`. It does not stop the download. A download changes nothing in the wiki and writes only
  a local file. The export of [ADR 005](./005-outline-write-guards.md) follows the same rule.
- **D24. Dry run.** `--dry-run` on the upload checks the file with a stat, plans the change, and sends no request. The
  plan shows the document ID and the size, and never the local path, the name, or the content type. A dry run of the
  download is refused, because the download is a read that writes a local file only when it runs.
- **D25. Size cap.** A file larger than 25 MiB (`domain.MaxAttachmentBytes`) is refused before any request. A download
  whose declared length is larger is refused before the body is read, and the body is read no further than the cap
  plus one byte. A create reply is capped at 10 MiB.
- **D26. No confirmation.** An upload adds an attachment. It is not destructive, so it takes no `--confirm`.
- **D27. URL rules.** Each address must be HTTPS, with a host and no user information. Only the source's own host
  receives the API key. The Location of a download redirect must name that host, and any other Location is refused and
  never followed. The file request refuses every redirect. A loopback, private, link-local, unspecified, or multicast address is
  refused unless it is the source's own host. Reserved and documentation ranges are not listed; they are not routed, and
  this record adds no routability allowlist. Each resolved address is checked again before the dial, and the dial
  uses the checked address. A request has a time limit of 2 minutes by default. The upload address may name a host other than the source's own,
  such as a presigned storage target, because the file goes to the address that the create reply names. The key never goes
  to such a host. This is a design rule: the stub and the specs exercise only the source's own host, so the live behaviour
  of a third-party address is unverified.
- **D28. Credentials and text.** The API key is never written to output, plans, errors, or logs. An error carries a
  reason code and never a URL or a key.
- **D29. Local paths.** `--out` names one file. A path that is not a regular file is refused, and a symbolic link is
  refused as well. A missing folder is created. A regular file is replaced through a temporary file in the same folder
  and a rename. The name keeps the caller's choice, so it is not limited to `.md` as the export is. An upload sends
  the file's base name, and it sends `application/octet-stream` when `--content-type` is omitted. No type is guessed
  from the extension.
- **D30. One send.** A create that fails after its request left is an unknown outcome. The adapter never retries it,
  and the caller sees the failure. An upload is never retried.
- **D31. No MCP tool.** The MCP server offers neither command, because neither has a catalog row. The catalog's
  generated attachment tools are unchanged.

## Consequences

- The spec engine and ADR 002 are unchanged. The architecture guard lists one more outbound adapter, which may use the
  network, and the contract gains attachment ports.
- The stub of the test kit answers the attachment routes and the file route. Scenarios CLI-565 to CLI-575 run at the
  unit, integration, and end-to-end levels.
- The Outline request and reply shapes of the attachment routes are unverified against a live server. This record does
  not claim that the first live run will succeed.
- The 25 MiB cap is retriever's own limit. The server may refuse a smaller file sooner, and that refusal is reported
  as it is.
- The new reasons reuse the existing exit statuses. As [ADR 005](./005-outline-write-guards.md) D21 requires, no
  status is added.
