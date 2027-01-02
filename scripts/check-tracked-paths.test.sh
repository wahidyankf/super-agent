#!/usr/bin/env bash
# Verify the tracked-path guard against the repository's own declared policy: a forbidden path anywhere in the Git index
# is refused, whether it is staged or already committed, as a pull-request checkout has it. Each case runs in a fixture
# repository it creates and removes; the checkout under test is never written.
set -euo pipefail

while IFS= read -r name; do
	unset "${name}"
done < <(git rev-parse --local-env-vars || true)
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1

repo=$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
work=$(mktemp -d "${TMPDIR:-/tmp}/tracked-paths-test.XXXXXX")
work=$(CDPATH='' cd -- "${work}" && pwd -P)
trap 'rm -rf -- "$work"' EXIT HUP INT TERM
failures=0
fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

guard="${repo}/scripts/check-tracked-paths.sh"
[[ -f ${guard} ]] || {
	printf 'FAIL: the tracked-path guard is missing\n' >&2
	exit 1
}

fixture="${work}/repo"
in_fixture() {
	git -C "${fixture}" -c user.name=test -c user.email=test@example.invalid -c core.excludesFile=/dev/null "$@"
}
reset_fixture() {
	rm -rf -- "${fixture}" "${work}/linked"
	mkdir -p "${fixture}/scripts"
	cp "${guard}" "${fixture}/scripts/"
	cp "${repo}/repo-config.yml" "${repo}/rhino" "${repo}/rhino.lock" "${fixture}/"
	# The environment contract checks its names against the one file its detector lists, so the fixture carries that file.
	mkdir -p "${fixture}/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
	cp "${repo}/apps/retriever-cli/internal/retrieval/adapters/outbound/host/environment.go" "${fixture}/apps/retriever-cli/internal/retrieval/adapters/outbound/host/"
	git init -q "${fixture}"
	put README.md
	in_fixture add -A
	in_fixture commit -q -m fixture
}
# put PATH...: create synthetic files.
put() {
	local path
	for path in "$@"; do
		mkdir -p "$(dirname -- "${fixture}/${path}")"
		printf 'synthetic\n' >"${fixture}/${path}"
	done
}
stage() {
	put "$@"
	in_fixture add -f -- "$@"
}
commit_paths() {
	stage "$@"
	in_fixture commit -q -m paths
}
status=0
# run_guard [ENV=VALUE...]: run the fixture's guard from its root.
run_guard() {
	status=0
	(cd "${fixture}" && env "$@" bash scripts/check-tracked-paths.sh) >"${work}/output" 2>&1 || status=$?
}
allows() {
	run_guard "${@:2}"
	[[ ${status} == 0 ]] || fail "$1: refused with ${status}: $(head -n 3 "${work}/output" || true || true)"
}
# refuses CASE PATH [ENV=VALUE...]: the guard must exit 1 and name PATH.
refuses() {
	run_guard "${@:3}"
	[[ ${status} == 1 ]] || fail "$1: exit ${status}, expected 1"
	grep -Fq -- "$2" "${work}/output" || fail "$1: the finding does not name $2"
}

reset_fixture
allows 'a clean tree'

reset_fixture
commit_paths .env.example apps/web/.env.example repo-config.local.example.yml agent-context.local.example.yml \
	hippo.local.json.example
allows 'tracked example templates, at the root and beside a consumer'

reset_fixture
commit_paths .serena/README.md local-tmp/.gitkeep .commandcode/settings.json .claude/settings.json
allows 'tracked tool configuration beside machine-local tool files'

# Public behaviour specs about credential handling live in a folder with a protected name; only these two files may be
# tracked there.
reset_fixture
commit_paths specs/behaviours/credentials/README.md specs/behaviours/credentials/credentials.feature
allows 'the two tracked credential-handling specs'

reset_fixture
commit_paths docs/secrets.md libs/example/envfile/credentials.go
allows 'ordinary files whose names only mention a protected folder'

for path in .env apps/web/.env.production apps/web/.env.example.local apps/.env.example/.env repo-config.local.yml nested/agent-context.local.yml \
	.claude/agents/a.md .codex/agents/a.toml .opencode/agents/a.md .commandcode/agents/a.md .pi/agents/a.md \
	.agents/agents/a/AGENT.md secrets/token apps/web/secrets/key credentials/key apps/web/credentials/deep/key \
	secrets/.env.example apps/web/credentials/.env.example \
	Secrets/.env.example apps/web/CREDENTIALS/.env.example SECRETS/token apps/web/Credentials/key .ENV apps/web/.Env.local \
	Repo-Config.LOCAL.yml .Claude/Agents/a.md .PI/agents/a.md \
	hippo.local.json tools/hippo.local.json Hippo.LOCAL.json .claude/settings.local.json apps/web/.claude/settings.local.json \
	.commandcode/taste/taste.md .serena/memories/note.md .serena/cache/index .serena/project.yml .serena/project.local.yml \
	local-tmp/note.md specs/behaviours/credentials/token specs/behaviours/credentials/.env.example \
	specs/fixtures/credentials/credentials.feature \
	.rhino-adapter-transaction-1/a.md nested/.rhino-adapter-transaction-1/a.md; do
	reset_fixture
	commit_paths "${path}"
	refuses "${path} committed, nothing staged" "${path}"
done

reset_fixture
stage .env
refuses 'a forced add before its commit' .env

reset_fixture
stage hippo.local.json
refuses 'a forced add of the local resource policy before its commit' hippo.local.json

reset_fixture
commit_paths .env
in_fixture rm -q --cached .env
allows 'a staged removal of a tracked forbidden path'

# A partial commit hands its hook another index.
reset_fixture
cp "${fixture}/.git/index" "${work}/other-index"
put .env
GIT_INDEX_FILE="${work}/other-index" in_fixture add -f .env
allows 'the default index without the path'
refuses 'the index that Git names' .env GIT_INDEX_FILE="${work}/other-index"

reset_fixture
stage .env
refuses 'a hook environment that names the Git directory' .env GIT_DIR="${fixture}/.git" GIT_WORK_TREE="${fixture}"

reset_fixture
commit_paths .env
in_fixture worktree add -q "${work}/linked" -b linked
fixture="${work}/linked" refuses 'a linked worktree' .env
fixture="${work}/repo"

reset_fixture
printf 'not an index\n' >"${fixture}/.git/index"
run_guard
[[ ${status} != 0 ]] || fail 'an unreadable index passes'

# A cp that runs as the guard's own command stands in for what can happen while it copies the index.
shim="${work}/shim"
mkdir -p "${shim}"
# The shim expands its arguments and PPID when it runs, not here.
# shellcheck disable=SC2016
printf '#!/usr/bin/env bash\ncommand -p cp "$@"\nkill -s "$SHIM_SIGNAL" "$PPID"\n' >"${shim}/cp"
chmod +x "${shim}/cp"
reset_fixture
commit_paths .pi/agents/a.md
for stop in HUP:129 INT:130 TERM:143; do
	run_guard PATH="${shim}:${PATH}" SHIM_SIGNAL="${stop%:*}"
	[[ ${status} == "${stop#*:}" ]] || fail "${stop%:*} during the check: exit ${status}, expected ${stop#*:}"
done

printf '#!/usr/bin/env bash\nexit 0\n' >"${shim}/cp"
run_guard PATH="${shim}:${PATH}"
[[ ${status} == 1 ]] || fail "a check that judged no file of a non-empty index: exit ${status}, expected 1"
grep -Fq 'judged no file' "${work}/output" || fail 'a check that judged no file does not say so'

# A non-empty index whose only file is the allowed template judges no file, so the guard refuses it.
reset_fixture
in_fixture rm -q -r --cached -- .
stage .env.example
run_guard
[[ ${status} == 1 ]] || fail "an index whose only file is the template: exit ${status}, expected 1: $(head -n 3 "${work}/output" || true || true)"
grep -Fq 'judged no file' "${work}/output" || fail 'an index whose only file is the template does not say it judged no file'

# An unstaged edit to the file that the contract reads does not block a commit: the guard judges the index, not the tree.
reset_fixture
printf 'package host\n' >"${fixture}/apps/retriever-cli/internal/retrieval/adapters/outbound/host/environment.go"
run_guard
[[ ${status} == 0 ]] || fail "an unstaged edit to a contract file: exit ${status}, expected 0: $(head -n 3 "${work}/output" || true || true)"

# An intent-to-add entry is in the index but not in what a commit writes, so it is not judged and does not block the commit.
reset_fixture
put intent-only.txt
in_fixture add -N -- intent-only.txt
allows 'an intent-to-add file that a commit does not write'

reset_fixture
stage kept.txt
put intent-only.txt
in_fixture add -N -- intent-only.txt
allows 'a staged file next to an intent-to-add file'

# A judge that reports fewer files than the commit writes passes a part of the index, so the guard refuses it.
reset_fixture
commit_paths kept.txt
printf '#!/usr/bin/env bash\nprintf "checked 1 declared files, no findings\\n"\n' >"${fixture}/rhino"
chmod +x "${fixture}/rhino"
run_guard
[[ ${status} == 1 ]] || fail "a judge that counted fewer files than the index: exit ${status}, expected 1: $(head -n 3 "${work}/output" || true || true)"
grep -Fq 'judged 1 of' "${work}/output" || fail 'a judge that counted fewer files does not name the counts'

# An index that holds only intent-to-add files judges no file, and the message must name that cause, not the templates.
reset_fixture
in_fixture rm -q -r --cached -- .
put intent-only.txt
in_fixture add -N -- intent-only.txt
run_guard
[[ ${status} == 1 ]] || fail "an index of intent-to-add files only: exit ${status}, expected 1: $(head -n 3 "${work}/output" || true || true)"
grep -Fq 'intent-to-add' "${work}/output" || fail 'an index of intent-to-add files only does not name them'

if ((failures > 0)); then
	printf 'tracked-path guard test: %s failure(s)\n' "${failures}" >&2
	exit 1
fi
printf 'tracked-path guard test: all cases pass\n'
