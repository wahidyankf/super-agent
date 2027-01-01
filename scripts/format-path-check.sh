#!/usr/bin/env bash
# Reject selected symlinks and paths outside the snapshot before invoking a formatter.
# reject_format_path reports the refusal and ends the formatter, as every caller did.
reject_format_path() {
	printf 'Unsafe formatter path\n' >&2
	exit 1
}

validate_format_path() {
	local path=$1 component current="" rest
	[[ -n "${path}" && "${path}" != /* ]] || reject_format_path
	rest=${path}
	while [[ -n "${rest}" ]]; do
		component=${rest%%/*}
		if [[ "${rest}" == */* ]]; then rest=${rest#*/}; else rest=""; fi
		[[ "${component}" != '..' ]] || reject_format_path
		[[ -n "${component}" && "${component}" != '.' ]] || continue
		current=${current:+"${current}/"}${component}
		[[ ! -L "${current}" ]] || reject_format_path
		case "${component}" in *'*'* | *'?'* | *'['*) break ;; *) ;; esac
	done
}
