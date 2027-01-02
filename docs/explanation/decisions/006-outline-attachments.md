---
title: "ADR 006: Outline attachments"
description: Decides how retriever downloads an Outline attachment and uploads a file as one, with the spec engine closed.
category: explanation
tags:
  - explanation
  - decision
---

# ADR 006: Outline attachments

**Status:** accepted on 2026-12-17, after a live check. It adds two commands, `outline attachments get` and
`outline attachments upload`, and it keeps the spec engine closed, as [ADR 002](./002-spec-language-extensions.md)
requires. The live check ran against a hosted Outline with release v0.4.2: a file was uploaded to a draft, listed,
downloaded through the guarded storage redirect and compared byte for byte, and then the attachment and the draft were
deleted.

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
- **D25. Size cap.** A file larger than 25 MiB (`contract.MaxAttachmentBytes`) is refused before any request. A download
  whose declared length is larger is refused before the body is read, and the body is read no further than the cap
  plus one byte. A create reply is capped at 10 MiB.
- **D26. No confirmation.** An upload adds an attachment. It is not destructive, so it takes no `--confirm`.
- **D27. URL rules.** Each address must be HTTPS, with a host and no user information. Only the source's own origin,
  meaning its scheme, host, and port, receives the API key. The Location of a download redirect must name that host, and
  any other Location is refused and never followed. The file request refuses every redirect. The decision update of
  2026-12-17 replaces the refusal of another host in this rule. A loopback, private, link-local, unspecified, or
  multicast IP address is refused unless it is the source's own host. For every other host, each resolved address must
  pass the check before the dial: one refused address refuses the whole name, and the dial uses the first address of the
  answer. The source's own host and port are dialled by name, with no check. Documentation ranges are not listed; they
  are not routed, so a dial to one fails. A request has a time limit of 2 minutes by default. The upload address may
  name a host other than the source's own, such as a presigned storage target, because the file goes to the address that
  the create reply names. The key never goes to such a host. This is a design rule: the stub and the specs exercise only
  the source's own host, so the live behaviour of a third-party address is unverified.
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
- The stub of the test kit answers the attachment routes and the file route. The unit and integration suites run every
  scenario of CLI-565 to CLI-581. The end-to-end suite runs all of them except CLI-576 and CLI-578 to CLI-581, which
  carry an end-to-end exemption, because the built binary cannot reach the in-process storage host.
- The Outline request and reply shapes of the attachment routes are unverified against a live server. This record does
  not claim that the first live run will succeed.
- The 25 MiB cap is retriever's own limit. The server may refuse a smaller file sooner, and that refusal is reported
  as it is.
- The new reasons reuse the existing exit statuses. As [ADR 005](./005-outline-write-guards.md) D21 requires, no
  status is added.

## Decision update, 2026-12-17: one anonymous redirect to another host

A hosted Outline wiki answers `attachments.redirect` with a redirect to a signed storage address on another host. D27
refused every such redirect, so a download from a hosted wiki failed. This update replaces that refusal. The other parts
of D27 stand.

- **D27a. One redirect to another origin.** A download follows one 302, 303, or 307 to a target with another origin,
  meaning another scheme, host, or port. A redirect to the source's own origin keeps its rules. The URL rules of D27b
  are checked before the status. So a redirect whose target breaks them is `attachment_url_refused` whatever its status,
  such as a 301 to a plain HTTP target or to an IP literal. Any other status to a target that passes is
  `attachment_redirect_refused`, such as a 300, 301, or 308.
- **D27b. Target rules.** The target must be HTTPS. It must name a host that is not an IP literal, not `localhost`, and
  not a name under `.localhost`, and it must carry no user information. The host comparison ignores case and a trailing
  dot. Each address that the name resolves to is checked when it is dialled. One refused address refuses the whole name,
  so a mixed answer is never dialled. Otherwise the connection uses the first address, by that address. A loopback,
  private, link-local, unspecified, or multicast address is refused. So is an address in the "this network" block, the
  shared address space (RFC 6598), the benchmarking range (RFC 2544), the IETF protocol assignments block (RFC 6890), or
  the reserved block that holds the broadcast address. An IPv6 NAT64 address (RFC 6052) or 6to4 address (RFC 3056) is
  refused when its embedded IPv4 address is refused. The deprecated IPv6 site-local prefix (RFC 3879) is refused. Each
  refusal is `attachment_url_refused`.
- **D27c. Anonymous request.** The second request is built fresh and has no header. It carries no key, cookie, or
  Outline header. It uses a client with no proxy, no cookie jar, and no redirect. The signed address is not put in any
  output or error text.
- **D27d. Failures.** A second redirect, a status that is not 2xx, and a file over 25 MiB are
  `attachment_redirect_failed`. A timeout or an unreachable host keeps its existing code.
- **D27e. Test seam only.** Plain HTTP, a replaced transport, and a replaced address check are set by Go test code only,
  through `RedirectSeam`. No environment variable, config key, or flag reaches them. A wiring test checks this.

The threat model and the residual risks are in the [companion
page](./006-outline-attachments/001-redirect-threat-model.md). A live check against a hosted wiki is still needed before
release.
