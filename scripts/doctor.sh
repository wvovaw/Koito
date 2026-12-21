#!/bin/sh
# Read-only environment preflight for Koito.
#
# Shell on purpose: this must run on a machine where Go/Node are not installed
# yet, so it cannot be written in either of them.
set -u
cd "$(dirname "$0")/.." || exit 1

fails=0
warns=0

ok()   { printf '  \033[32mok\033[0m    %-12s %s\n' "$1" "$2"; }
warn() { printf '  \033[33mwarn\033[0m  %-12s %s\n' "$1" "$2"; warns=$((warns + 1)); }
fail() { printf '  \033[31mFAIL\033[0m  %-12s %s\n' "$1" "$2"; fails=$((fails + 1)); }
have() { command -v "$1" >/dev/null 2>&1; }
PNPM=${PNPM:-pnpm}

# version_at_least 1.27.5 1.25.0
version_at_least() {
	[ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n1)" = "$2" ]
}

printf '\nKoito environment\n\n'

# go ---------------------------------------------------------------------
want_go=$(sed -n 's/^go //p' go.mod | head -n1)
if ! have go; then
	fail go "not installed; install Go >= $want_go"
else
	have_go=$(go env GOVERSION | sed 's/^go//')
	if version_at_least "$have_go" "$want_go"; then
		ok go "$have_go (go.mod wants $want_go)"
	else
		fail go "$have_go is older than go.mod's $want_go"
	fi
	if go list -m all >/dev/null 2>&1; then
		ok "go modules" "downloaded"
	else
		fail "go modules" "missing; run 'make go.deps'"
	fi
fi

# native deps for CGO (bimg) ---------------------------------------------
if ! have pkg-config; then
	fail pkg-config "not installed; needed to build bimg"
elif vips=$(pkg-config --modversion vips 2>/dev/null); then
	ok libvips "$vips"
else
	fail libvips "not found; install libvips-dev (Arch: libvips)"
fi

if [ -f build/cgo/vips/vips7compat.h ]; then
	ok "cgo headers" "build/cgo/vips"
else
	fail "cgo headers" "build/cgo/vips/vips7compat.h is missing"
fi

# node + pnpm ------------------------------------------------------------
want_node=$(tr -d '[:space:]' < .nvmrc 2>/dev/null)
if ! have node; then
	fail node "not installed; nvm use"
else
	have_node=$(node -v | sed 's/^v//')
	if [ -z "$want_node" ]; then
		warn node "v$have_node (.nvmrc is missing)"
	elif [ "${have_node%%.*}" = "${want_node%%.*}" ]; then
		ok node "v$have_node (.nvmrc: $want_node)"
	else
		warn node "v$have_node, .nvmrc wants $want_node"
	fi
fi

# pnpm comes from corepack, so the version itself lives in package.json
if ! have corepack; then
	fail corepack "not installed; ships with node"
elif pnpm_version=$($PNPM --version 2>/dev/null); then
	ok pnpm "$pnpm_version"
else
	fail pnpm "missing; run 'corepack enable pnpm'"
fi

if [ -d node_modules/.pnpm ]; then
	ok "node deps" "node_modules (apps/web + apps/docs)"
else
	fail "node deps" "missing; run 'make web.deps'"
fi

# tools ------------------------------------------------------------------
for tool in golangci-lint lefthook oapi-codegen; do
	if [ -x "bin/$tool" ]; then
		version=$(bin/"$tool" --version 2>/dev/null | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -n1)
		ok tools "$tool ${version:-?}"
	else
		fail tools "bin/$tool missing; run 'make tools'"
	fi
done

# git hooks --------------------------------------------------------------
missing=""
for hook in pre-commit pre-push; do
	[ -x ".git/hooks/$hook" ] || missing="$missing $hook"
done
if [ -n "$missing" ]; then
	warn "git hooks" "missing$missing; run 'make hooks.install'"
else
	ok "git hooks" "pre-commit, pre-push"
fi

# summary ----------------------------------------------------------------
printf '\n'
if [ "$fails" -gt 0 ]; then
	printf '  %d blocking issue(s), %d warning(s). Fix with: make setup\n\n' "$fails" "$warns"
	exit 1
fi
if [ "$warns" -gt 0 ]; then
	printf '  ready, %d warning(s)\n\n' "$warns"
	exit 0
fi
printf '  ready\n\n'
