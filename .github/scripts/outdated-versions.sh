#!/usr/bin/env bash
# outdated-versions.sh: lists the pinned versions that Dependabot can't read and that have a newer release:
# the tools in mise.toml, the Postgres image (BOLDLY_POSTGRES_IMAGE in mise.toml) and Go's version (go.mod).
# Prints a Markdown table, one row per outdated pin, or nothing when everything is current.
# Run by task deps:outdated, and every week by .github/workflows/outdated.yaml, which turns the table into an issue.

set -euo pipefail

# --- Lookups: each prints what it found. The test replaces these with fixed answers, so it needs no network. ---

# mise_outdated: mise's own report on the tools in mise.toml, as JSON: {"tool": {"current": …, "latest": …}, …}.
# --bump compares with the newest release overall; our pins are exact versions, so without it nothing is newer.
mise_outdated() {
  mise outdated --bump --json
}

# postgres_tags: every Postgres image tag on Docker Hub whose name contains "-alpine", one per line.
postgres_tags() {
  curl -fsS 'https://hub.docker.com/v2/repositories/library/postgres/tags?page_size=100&name=-alpine' |
    jq -r '.results[].name'
}

# go_releases: Go's current releases from go.dev, newest first, one per line, e.g. "go1.27.5".
go_releases() {
  curl -fsS 'https://go.dev/dl/?mode=json' | jq -r '.[].version'
}

# pinned_postgres: the Postgres image tag mise.toml pins, e.g. "19.0-alpine".
pinned_postgres() {
  sed -n 's/^BOLDLY_POSTGRES_IMAGE = "postgres:\(.*\)"$/\1/p' mise.toml
}

# pinned_go: the Go version go.mod names on its "go" line, e.g. "1.27.4".
pinned_go() {
  sed -n 's/^go //p' go.mod
}

# --- Comparing ---

# newest: the highest of the versions on stdin. sort -V orders numbers as numbers, so 1.10 comes after 1.9.
newest() {
  sort -V | tail -n 1
}

# row: prints one table row if "latest" is newer than "pinned".
row() {
  local what="$1" pinned="$2" latest="$3" where="$4"
  if [[ -n "$latest" && "$latest" != "$pinned" && "$(printf '%s\n%s\n' "$pinned" "$latest" | newest)" == "$latest" ]]; then
    echo "| $what | $pinned | $latest | $where |"
  fi
}

main() {
  local rows="" pg pg_major

  # Tools: mise only lists the ones with a newer release. @tsv prints each as tab-separated fields.
  while IFS=$'\t' read -r tool current latest; do
    rows+="$(row "$tool" "$current" "$latest" mise.toml)"$'\n'
  done < <(mise_outdated | jq -r 'to_entries[] | [.key, .value.current, .value.latest] | @tsv')

  # Postgres: the newest release of the same major version (19.x), in the same variant (-alpine).
  # A new major version needs a data migration, so it is a decision to take on purpose, not an update.
  pg="$(pinned_postgres)"
  pg_major="${pg%%.*}" # ${var%%.*}: the text before the first ".", e.g. "19"
  rows+="$(row postgres "$pg" "$(postgres_tags | grep -E "^${pg_major}\.[0-9]+-alpine$" | newest)" mise.toml)"$'\n'

  # Go: the newest release overall; go.mod writes it without the "go" prefix.
  rows+="$(row go "$(pinned_go)" "$(go_releases | sed 's/^go//' | newest)" go.mod)"$'\n'

  rows="$(grep -v '^$' <<<"$rows" || true)" # drop the empty lines left by pins that are current
  if [[ -n "$rows" ]]; then
    echo "| What | Pinned | Newest | Where |"
    echo "|---|---|---|---|"
    echo "$rows"
  fi
}

# Run main only when the script is run, not when the test loads it (source) to reach the functions above.
if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  main "$@"
fi
