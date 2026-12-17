---
title: "ADR 006: redirect threat model"
description: Threats of the one anonymous redirect that an attachment download may follow, with the control for each.
category: explanation
tags:
  - explanation
  - decision
  - threat-model
---

# ADR 006: redirect threat model

This page supports the decision update of 2026-12-17 in [ADR 006](../006-outline-attachments.md). A download may follow
one redirect to another origin. The assets are the API key, the signed storage address, and the local disk.

## Threats and controls

- **T1. The key goes to another host on the redirect.** The key goes only to the source's own origin, which is its
  scheme, host, and port. The second request is built fresh and has no header.
- **T2. Server-side request forgery to an internal address.** HTTPS only, a host name only, and a dial-time check of
  every resolved address. The check refuses loopback, private, link-local, shared, benchmarking, protocol-assignment,
  reserved, deprecated site-local, and transition addresses whose embedded IPv4 address is refused. One refused address
  refuses the whole name.
- **T3. DNS rebinding between the check and the connection.** The check runs on each address at dial time, and the
  connection uses the checked address, not the name.
- **T4. The signed address leaks into output or errors.** Error texts are fixed sentinels that name no address, and JSON
  output carries codes only. The tests check the signed value in the standard output, the standard error, the output
  folder, and the error text. The package has no logging, so no log line exists to check.
- **T5. A redirect chain keeps the download going elsewhere.** One hop only. A second redirect, a status that is not
  2xx, and an oversize file fail with a fixed code.
- **T6. A slow or oversize storage reply exhausts the caller.** The 2-minute default timeout and the 25 MiB cap apply,
  to the declared length and to the bytes read.
- **T7. The same host name on another port receives the key.** The origin includes the port, so another port is another
  origin. It gets no key, and its addresses are checked like those of any other host.

## Residual risks

- A public storage host that Outline names receives the signed address. That address is a bearer credential for one
  file, and the download needs it. Its lifetime is set by the wiki.
- The bytes come from a host that Outline chose, so they are untrusted. The size cap bounds them. The file is written to
  the path the caller named, as before.
- Documentation ranges are not refused, as D27 states. A dial to one of them fails, because the range is not routed.
- The TLS name check is tested with a server whose certificate does not name the storage host: the handshake fails, and
  no request reaches the server. The success path with a trusted certificate is not tested, because the file client
  uses the system roots.
- Nothing here is checked against a hosted storage host yet. A live check is still needed.
