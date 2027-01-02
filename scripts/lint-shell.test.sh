#!/usr/bin/env bash
# Self-test for scripts/lint-shell. A clean tree passes. Each seeded defect fails the gate with a non-zero status.
set -euo pipefail

root=$(pwd -P)
scratch=$(mktemp -d "${TMPDIR:-/tmp}/super-lint-shell-test.XXXXXX")
trap 'rm -rf -- "$scratch"' EXIT

# make_fixture <dir>: a git repository holding copies of the gate, its tool-version check, and the pins it reads.
make_fixture() {
	mkdir -p "$1/scripts/lib"
	cp "${root}/scripts/lint-shell" "$1/scripts/lint-shell"
	cp "${root}/scripts/check-tool-versions.mjs" "$1/scripts/check-tool-versions.mjs"
	cp "${root}/scripts/lib/entry.mjs" "${root}/scripts/lib/tool-versions.mjs" "$1/scripts/lib/"
	cp "${root}/.mise.toml" "$1/.mise.toml"
	cp "${root}/.shellcheckrc" "$1/.shellcheckrc"
	git -C "$1" init -q
}

# run_gate <dir> [path...]: runs the gate in the fixture, recording its status in gate_status and its output in out.
run_gate() {
	local dir=$1
	shift
	gate_status=0
	(cd -- "${dir}" && ./scripts/lint-shell "$@") >"${scratch}/out" 2>&1 || gate_status=$?
}

# expect_status <label> zero|fail: checks the last run_gate status and prints it with its label.
expect_status() {
	local label=$1 want=$2
	if [[ "${want}" == zero && "${gate_status}" -ne 0 ]]; then
		echo "FAIL ${label}: exit ${gate_status}, expected 0"
		cat "${scratch}/out"
		exit 1
	fi
	if [[ "${want}" == fail && "${gate_status}" -eq 0 ]]; then
		echo "FAIL ${label}: exit 0, expected a failure"
		cat "${scratch}/out"
		exit 1
	fi
	echo "ok ${label}: exit ${gate_status}"
}

# Clean tree: a bash script and an extensionless sh hook, both clean under every check.
clean="${scratch}/clean"
make_fixture "${clean}"
mkdir -p "${clean}/scripts"
printf '#!/usr/bin/env bash\nset -euo pipefail\necho ok\n' >"${clean}/scripts/ok.sh"
printf '#!/bin/sh\necho hook\n' >"${clean}/hook"
git -C "${clean}" add -A
run_gate "${clean}"
expect_status "clean tree" zero

# Seeded ShellCheck finding at the info severity, which the old warning threshold hid.
info="${scratch}/info"
make_fixture "${info}"
mkdir -p "${info}/scripts"
printf "#!/usr/bin/env bash\necho \"\$HOME\" >/dev/null\n" >"${info}/scripts/info.sh"
git -C "${info}" add -A
run_gate "${info}"
expect_status "seeded info-severity shellcheck finding" fail

# Seeded finding in an extensionless file, found by its shell shebang alone.
hook="${scratch}/hook"
make_fixture "${hook}"
printf "#!/bin/sh\necho \$HOME >/dev/null\n" >"${hook}/pre-push"
git -C "${hook}" add -A
run_gate "${hook}"
expect_status "seeded finding in an extensionless shebang file" fail

# Seeded shfmt-only finding: ShellCheck is clean, but the indentation is not the formatter's.
fmt="${scratch}/fmt"
make_fixture "${fmt}"
mkdir -p "${fmt}/scripts"
printf '#!/usr/bin/env bash\nif true; then\n    echo hi\nfi\n' >"${fmt}/scripts/fmt.sh"
git -C "${fmt}" add -A
run_gate "${fmt}"
expect_status "seeded shfmt-only finding" fail

# The handed paths never narrow the lint: the finding sits in a file the caller did not name.
narrow="${scratch}/narrow"
make_fixture "${narrow}"
mkdir -p "${narrow}/scripts"
printf '#!/usr/bin/env bash\necho ok\n' >"${narrow}/scripts/ok.sh"
printf "#!/usr/bin/env bash\necho \$HOME\n" >"${narrow}/scripts/bad.sh"
git -C "${narrow}" add -A
run_gate "${narrow}" scripts/ok.sh
expect_status "finding outside the handed paths" fail

# An empty listing fails closed: no tracked shell file is not a pass.
empty="${scratch}/empty"
make_fixture "${empty}"
printf 'plain\n' >"${empty}/notes.txt"
git -C "${empty}" add -- notes.txt
run_gate "${empty}"
expect_status "empty listing" fail
grep -q 'no tracked shell file' "${scratch}/out"

# A failed listing fails closed: a corrupt index makes git ls-files fail while the repository is still found.
broken="${scratch}/broken"
make_fixture "${broken}"
mkdir -p "${broken}/scripts"
printf '#!/usr/bin/env bash\necho ok\n' >"${broken}/scripts/ok.sh"
git -C "${broken}" add -A
printf 'not an index' >"${broken}/.git/index"
run_gate "${broken}"
expect_status "failed listing" fail
grep -q 'cannot list the tracked files' "${scratch}/out"
