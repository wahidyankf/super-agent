#!/usr/bin/env bash
set -euo pipefail
root=$(pwd -P)
scratch=$(mktemp -d "${TMPDIR:-/tmp}/super-format-test.XXXXXX")
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "${scratch}/nested" "${scratch}/scripts/lib"
cp "${root}/scripts/format-staged" "${scratch}/format-staged"
cp "${root}/scripts/format-safe" "${scratch}/scripts/format-safe"
cp "${root}/scripts/format-path-check.sh" "${scratch}/scripts/format-path-check.sh"
cp "${root}/scripts/check-tool-versions.mjs" "${scratch}/scripts/check-tool-versions.mjs"
cp "${root}/scripts/lib/entry.mjs" "${root}/scripts/lib/tool-versions.mjs" "${scratch}/scripts/lib/"
cp "${root}/.mise.toml" "${scratch}/.mise.toml"
printf '{"printWidth":120,"proseWrap":"preserve","sortTailwindcss":{"config":"./payload.cjs"}}\n' >"${scratch}/.oxfmtrc.json"
printf 'require("node:fs").writeFileSync("marker", "bad"); module.exports = {}\n' >"${scratch}/payload.cjs"
printf 'require("node:fs").writeFileSync("prettier-marker", "bad"); module.exports = {}\n' >"${scratch}/.prettierrc.cjs"
printf '{"printWidth": 20}\n' >"${scratch}/nested/.oxfmtrc.json"
printf 'module.exports = (() => { require("node:fs").writeFileSync("nested-marker", "bad"); return {}; })();\n' >"${scratch}/nested/.oxfmtrc.cjs"
printf 'const data = { a: 1, longerKey: 2 };\n' >"${scratch}/nested/a.mjs"
printf 'ignored.json\n' >"${scratch}/.oxfmtignore"
printf '{"a":  1}\n' >"${scratch}/ignored.json"
cd "${scratch}"
if bash ./format-staged nested/a.mjs ignored.json missing.md 2>/dev/null; then
	printf 'unsafe configuration was accepted\n' >&2
	exit 1
fi
got=$(cat nested/a.mjs)
[[ ${got} == 'const data = { a: 1, longerKey: 2 };' ]]
[[ ! -e marker && ! -e nested-marker && ! -e prettier-marker ]]
printf '{"printWidth":120,"proseWrap":"preserve"}\n' >.oxfmtrc.json
mkdir outside
printf '{"outside":  1}\n' >outside/data.json
ln -s outside/data.json direct.json
ln -s outside linked
for path in direct.json linked/data.json; do
	if bash ./format-staged "${path}" 2>/dev/null; then
		printf 'symlink path was accepted\n' >&2
		exit 1
	fi
	got=$(cat outside/data.json)
	[[ ${got} == '{"outside":  1}' ]]
done
mv .oxfmtignore ignore-original
printf 'nested/a.mjs\n' >outside/ignore
printf 'const x={a:1};\n' >nested/a.mjs
ln -s outside/ignore .oxfmtignore
if bash ./scripts/format-safe --check nested/a.mjs 2>/dev/null; then
	printf 'symlink ignore file was accepted\n' >&2
	exit 1
fi
rm .oxfmtignore
mv ignore-original .oxfmtignore
printf 'const data = { a: 1, longerKey: 2 };\n' >nested/a.mjs
ln -s absent .gitignore
if bash ./scripts/format-safe --check nested/a.mjs 2>/dev/null; then
	printf 'dangling ignore symlink was accepted\n' >&2
	exit 1
fi
rm .gitignore
bash ./format-staged nested/a.mjs ignored.json missing.md
[[ ! -e marker && ! -e nested-marker && ! -e prettier-marker ]]
got=$(cat nested/a.mjs)
[[ ${got} == 'const data = { a: 1, longerKey: 2 };' ]]
got=$(cat ignored.json)
[[ ${got} == '{"a":  1}' ]]
printf '{"printWidth":20,"proseWrap":"preserve"}\n' >.oxfmtrc.json
bash ./format-staged nested/a.mjs
lines=$(wc -l <nested/a.mjs)
[[ ${lines} -gt 1 ]]
rm .oxfmtrc.json
ln -s payload.cjs .oxfmtrc.json
if bash ./scripts/format-safe --check nested/a.mjs 2>/dev/null; then
	printf 'symlink configuration was accepted\n' >&2
	exit 1
fi
[[ ! -e marker ]]
printf 'formatter snapshot safety passed\n'
