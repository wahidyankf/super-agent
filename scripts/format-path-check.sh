#!/usr/bin/env bash
# Reject selected symlinks and paths outside the snapshot before invoking a formatter.
validate_format_path() {
	local path=$1 component current="" rest
	[[ -n "$path" && "$path" != /* ]] || return 1
	rest=$path
	while [[ -n "$rest" ]]; do
		component=${rest%%/*}
		if [[ "$rest" == */* ]]; then rest=${rest#*/}; else rest=""; fi
		[[ "$component" != '..' ]] || return 1
		[[ -n "$component" && "$component" != '.' ]] || continue
		current=${current:+"$current/"}$component
		[[ ! -L "$current" ]] || return 1
		case "$component" in *'*'* | *'?'* | *'['*) break ;; esac
	done
}
