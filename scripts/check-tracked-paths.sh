#!/usr/bin/env bash
# Refuse a forbidden path anywhere in the Git index. `env validate` judges the changes staged against HEAD, and a
# pull-request checkout stages nothing, so it is shown the whole index instead: a copy of it beside an empty Git
# directory, where every path is new. The patterns stay in `environment.staged` in repo-config.yml. Only names are
# judged; no file is opened for them.
#
# The guard judges the index under a copy of the policy that holds no example, no contract, and no detector. A contract
# declares a template and reads the working tree, so judging it here would count a file that is not in the index, and
# an unstaged edit would block an unrelated commit. The guard then requires that the count of judged files equals the
# number of index entries it judged, so a pass that judged part of the index is refused too.
set -euo pipefail

repo_root=$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
cd -- "${repo_root}"

# Read the index path before clearing Git's variables: a hook names the index it is committing.
index=$(git rev-parse --git-path index)
tracked=$(git ls-files)
scratch=$(mktemp -d "${TMPDIR:-/tmp}/tracked-paths.XXXXXX")
# A signal must end the run: going on after the clean-up would judge an empty index and pass.
trap 'rm -rf -- "$scratch"' EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
cp -- "${index}" "${scratch}/index"
# A copy that wrote no index judges nothing. A declared file in the contract must not stand in for the index.
if [[ ! -s ${scratch}/index ]]; then
	printf '[tracked-paths] the guard judged no file of a non-empty index: the index copy is missing\n' >&2
	exit 1
fi
while IFS= read -r name; do
	unset "${name}"
done < <(git rev-parse --local-env-vars || true)
# `allowed` takes exact paths only, so the one template each consumer may keep leaves the copy first. A template in a
# protected folder stays, as the agent policy protects the whole folder.
GIT_INDEX_FILE="${scratch}/index" git ls-files -z -- ':(glob)**/.env.example' \
	':(exclude,glob,icase)**/secrets/**' ':(exclude,glob,icase)**/credentials/**' |
	GIT_INDEX_FILE="${scratch}/index" git update-index -z --force-remove --stdin
# Count what a commit would write. git leaves an intent-to-add entry out of the tree it writes, so the guard does not
# judge it either: a file added with `git add -N` is not committed, and it must not block the commit.
tree=$(GIT_INDEX_FILE="${scratch}/index" git write-tree) || {
	printf '[tracked-paths] the guard could not write the index tree, so it judged no file\n' >&2
	exit 1
}
entries=$(git ls-tree -r --name-only "${tree}" | wc -l)
# An index with nothing left to judge is refused. The cause is named: the index held only the allowed templates, or only
# intent-to-add files, which a commit does not write.
if [[ -n ${tracked} ]] && ((entries == 0)); then
	indexed=$(GIT_INDEX_FILE="${scratch}/index" git ls-files | wc -l)
	if ((indexed == 0)); then
		printf '[tracked-paths] the guard judged no file of a non-empty index: it holds only allowed templates\n' >&2
	else
		printf '[tracked-paths] the guard judged no file of a non-empty index: it holds only intent-to-add files, which a commit does not write\n' >&2
	fi
	exit 1
fi

# The policy copy: the same document without the example, contract, and detector blocks of the environment section.
mkdir -p "${scratch}/policy"
awk '
/^environment:/ { in_env = 1; print; next }
/^[^ #]/ { in_env = 0; skip = 0 }
in_env && /^  (examples|contracts|detectors):/ { skip = 1; next }
in_env && /^  [A-Za-z]/ { skip = 0 }
!skip { print }
' repo-config.yml >"${scratch}/policy/repo-config.yml"
git init -q "${scratch}/empty"

status=0
report=$(GIT_DIR="${scratch}/empty/.git" GIT_WORK_TREE="${repo_root}" GIT_INDEX_FILE="${scratch}/index" \
	./rhino env validate --root "${scratch}/policy" 2>&1) || status=$?
printf '%s\n' "${report}"
((status == 0)) || exit "${status}"
# Every index entry must be judged. A count below the entries is a pass that judged part of the index.
judged=$(sed -n 's/.*checked \([0-9][0-9]*\) declared files.*/\1/p' <<<"${report}")
if [[ -n ${tracked} ]] && [[ ${judged} != "${entries}" ]]; then
	printf '[tracked-paths] the guard judged %s of %s index files\n' "${judged:-0}" "${entries}" >&2
	exit 1
fi
