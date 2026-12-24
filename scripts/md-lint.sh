#!/bin/sh
# Lint or fix Markdown with rumdl, excluding vendored skills from skills-lock.json.
set -eu

cd "$(dirname "$0")/.." || exit 1

RUMDL=${RUMDL:-rumdl}
if ! command -v "$RUMDL" >/dev/null 2>&1; then
	echo "rumdl not found: run 'make tools'" >&2
	exit 1
fi

if [ ! -f skills-lock.json ]; then
	echo "skills-lock.json not found" >&2
	exit 1
fi

excludes=$(
	awk '
		/^  "skills": \{$/ { in_skills = 1; next }
		in_skills && /^  \},?$/ { in_skills = 0 }
		in_skills {
			line = $0
			sub(/^    "/, "", line)
			sub(/": \{$/, "", line)
			if (line != $0) {
				printf "%s.agents/skills/%s", sep, line
				sep = ","
			}
		}
	' skills-lock.json
)

fix=0
if [ "${1:-}" = "--fix" ]; then
	fix=1
	shift
fi

if [ "$#" -eq 0 ]; then
	set -- .
fi

if [ "$fix" -eq 1 ]; then
	if [ -n "$excludes" ]; then
		exec "$RUMDL" check --fix --exclude "$excludes" "$@"
	fi
	exec "$RUMDL" check --fix "$@"
fi

if [ -n "$excludes" ]; then
	exec "$RUMDL" check --exclude "$excludes" "$@"
fi
exec "$RUMDL" check "$@"
