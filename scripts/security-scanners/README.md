# Security scanners

Local static-scan rules and the inputs that prove them. The scanners run in the pull-request gate, over the repository
itself, and each rule has its own test.

- [`semgrep/`](./semgrep/) holds the Semgrep rules for JavaScript and TypeScript, and the rule tests that prove each one
  matches its insecure lines and none of its safe lines.
