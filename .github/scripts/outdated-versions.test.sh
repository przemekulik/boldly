#!/usr/bin/env bash
# outdated-versions.test.sh: tests for outdated-versions.sh. It loads the script's functions, replaces the lookups
# (mise, Docker Hub, go.dev, the pinned versions) with fixed answers, and checks the table main prints.
# Needs no network. Run by task ci:test.

# The lookups this file replaces are called by the script's main, which shellcheck can't follow.
# shellcheck disable=SC2329
set -euo pipefail

# source: run the script in this shell, so its functions exist here; its main does not run (see its last lines).
# shellcheck source-path=SCRIPTDIR  # tells shellcheck to look for the loaded file next to this one
source "$(dirname "$0")/outdated-versions.sh"
failures=0

# The fixed answers each case can change. The lookups below print them instead of asking the network.
pinned_pg=19.0-alpine
pinned_go_version=1.27.4
mise_json='{}'
pg_tags=$'19.0-alpine\n18.7-alpine\n19.0\n20.0-alpine'
go_list=$'go1.27.4\ngo1.26.12'

mise_outdated() { echo "$mise_json"; }
postgres_tags() { echo "$pg_tags"; }
go_releases() { echo "$go_list"; }
pinned_postgres() { echo "$pinned_pg"; }
pinned_go() { echo "$pinned_go_version"; }

header=$'| What | Pinned | Newest | Where |\n|---|---|---|---|'

# check: compares main's output with the expected one and reports the case.
check() {
  local name="$1" want="$2" got
  got="$(main)"
  if [[ "$got" == "$want" ]]; then
    echo "ok   $name"
  else
    echo "FAIL $name"
    echo "     want: $want"
    echo "     got:  $got"
    failures=$((failures + 1))
  fi
}

check "everything current gives no output" ""

go_list=$'go1.27.5\ngo1.26.12'
check "newer Go release gives a go.mod row" "$header
| go | 1.27.4 | 1.27.5 | go.mod |"

go_list=$'go1.27.10\ngo1.27.9'
check "versions compare as numbers, 1.27.10 after 1.27.4" "$header
| go | 1.27.4 | 1.27.10 | go.mod |"

go_list=$'go1.27.4'
pg_tags=$'19.0-alpine\n19.2-alpine\n19.10-alpine\n19.11\n20.0-alpine'
check "newer Postgres of the same major and variant only" "$header
| postgres | 19.0-alpine | 19.10-alpine | mise.toml |"

pg_tags=$'19.0-alpine'
mise_json='{"task":{"current":"3.55.0","latest":"3.56.0"},"buf":{"current":"1.76.0","latest":"1.77.1"}}'
check "outdated tools from mise give one row each" "$header
| task | 3.55.0 | 3.56.0 | mise.toml |
| buf | 1.76.0 | 1.77.1 | mise.toml |"

mise_json='{}'
go_list=$'go1.27.3'
check "an older release than the pin gives no row" ""

# check_fails: main must stop with an error, not print "all current". It runs in a subshell ( … ), so its exit
# does not end this test script.
check_fails() {
  local name="$1"
  if (main >/dev/null 2>&1); then
    echo "FAIL $name"
    echo "     want: an error, got: success"
    failures=$((failures + 1))
  else
    echo "ok   $name"
  fi
}

postgres_tags() { return 1; } # Docker Hub can't be reached
check_fails "a failed Docker Hub lookup is an error, not all current"
postgres_tags() { echo "$pg_tags"; }

go_releases() { return 1; } # go.dev can't be reached
check_fails "a failed go.dev lookup is an error, not all current"

go_releases() { echo ""; } # go.dev answers, but with nothing in it
check_fails "an empty go.dev answer is an error"
go_releases() { echo "$go_list"; }

mise_outdated() { return 1; } # mise fails
check_fails "a failed mise check is an error"
mise_outdated() { echo "$mise_json"; }

if ((failures > 0)); then
  echo "$failures case(s) failed"
  exit 1
fi
