---
title: Script test support
description: The cases and fakes that the unit and integration tests of the scripts share.
when_to_use: Read this when you add a script test case, or change a fake that a unit test runs on.
---

# Script test support

A case file holds assertions once. The unit test runs them on fakes held in memory, and the integration test runs them on
real files and processes. Nothing here is a production script, so no coverage gate measures it.

## Entries

- [`alternative-proofs-cases.mjs`](./alternative-proofs-cases.mjs) holds the cases of the alternative-proof check.
- [`env-template-cases.mjs`](./env-template-cases.mjs) holds the cases of the environment template check.
- [`js-toolchain-checker-cases.mjs`](./js-toolchain-checker-cases.mjs) holds the command, workflow, and Dockerfile
  cases of the toolchain check.
- [`js-toolchain-rules-cases.mjs`](./js-toolchain-rules-cases.mjs) holds one case per rule of the toolchain check.
- [`tool-versions-cases.mjs`](./tool-versions-cases.mjs) holds the cases of the tool-version check.
- [`fake_host.py`](./fake_host.py) holds the in-memory file system, removal, and process fakes of the Python unit tests.
- [`retire_refusal_cases.py`](./retire_refusal_cases.py) holds the refusal cases of npm retirement.
