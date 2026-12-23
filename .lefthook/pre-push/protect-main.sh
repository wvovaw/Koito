#!/bin/sh
set -eu

override="${ALLOW_PUSH_TO_MAIN:-0}"
status=0

while read -r local_ref local_oid remote_ref remote_oid || [ -n "${local_ref:-}" ]; do
	[ -n "${local_ref:-}" ] || continue
	[ "$override" = "1" ] && continue
	case "$remote_ref" in
		refs/heads/main|refs/heads/master)
			printf 'Refusing direct push to %s.\n' "$remote_ref" >&2
			printf 'Push a feature branch and open a PR instead, or set ALLOW_PUSH_TO_MAIN=1 for this one push.\n' >&2
			status=1
			;;
	esac
done

exit "$status"
