# Composite Actions

Local composite actions that give the workflows one repeatable toolchain setup. They target GitHub-hosted runners.
`setup-lint-tools` pins Linux x86_64 assets only.

- [setup-node](setup-node/action.yml) — installs the Node.js and pnpm versions pinned in `.mise.toml`
  through mise, then runs `pnpm install --frozen-lockfile --ignore-scripts`. Set `run-pnpm-install` to `false` for a job that needs no Node-managed
  tool.
- [setup-go](setup-go/action.yml) — installs the pinned Go toolchain. The Go quality job and the cross-compile check use
  it. Its default version equals the `go` line of each Go module and of `go.work`. After the install it fails unless
  the installed release is that version, every `go.mod` under `apps` and `libs` and `go.work` declare it, and
  `go.work` uses exactly those modules. A `toolchain` line may be absent, but one that names another release is
  refused. Its cache key takes one or more dependency-file globs, one per line.
- [setup-lint-tools](setup-lint-tools/action.yml) — installs the shellcheck, actionlint, shfmt, and ripgrep release
  binaries that the declared gates call. Each asset is refused unless its SHA-256 matches the pinned digest.

Keep versions and installation logic in each `action.yml`, not in a calling workflow. Never put a credential or an
environment value in an action file.
