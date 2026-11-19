#!/usr/bin/env bash
# Stop hook: before Claude ends a turn, run the Go tests if Go code changed.
# Exit 2 = block the stop and send the failures back to Claude.

# Loop guard: if Claude is already continuing because of this hook, let it stop.
[ "$(jq -r '.stop_hook_active')" = "true" ] && exit 0

cd "$CLAUDE_PROJECT_DIR" || exit 0

# Only when Go code or dependencies have uncommitted changes.
git status --porcelain -- '*.go' go.mod go.sum | grep -q . || exit 0

if ! out=$(mise x -- go test ./... 2>&1); then
  printf 'go test ./... failed, fix before finishing:\n%s\n' "$(printf '%s\n' "$out" | tail -40)" >&2
  exit 2
fi
