#!/usr/bin/env bash
# changed-programs.test.sh: tests for changed-programs.sh. Each case builds a small throw-away git repository with
# the same folders as Boldly, inside a new temporary folder, changes some files, and checks which programs the script
# picks. Run by task ci:test.

set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/changed-programs.sh"
tmp="$(mktemp -d)"            # a new, empty temporary folder; nothing outside it is touched
trap 'rm -rf "$tmp"' EXIT     # trap: delete that folder however this script ends
failures=0

engine='{"name":"engine","path":"./engine/cmd/engine"}'
rest='{"name":"rest","path":"./adapters/rest/cmd/rest"}'

# new_repo: a fresh repository (its own new folder) with one file in every watched place, committed.
# Prints the folder, then that commit.
new_repo() {
  local dir
  dir="$(mktemp -d "$tmp/repo.XXXXXX")"
  (
    cd "$dir"
    git init -q
    git config user.email test@example.com
    git config user.name test
    mkdir -p engine adapters/rest internal gen deploy/docker docs
    for f in engine/a.go adapters/rest/a.go internal/a.go gen/a.go deploy/docker/go.Dockerfile docs/a.md go.mod; do
      echo one >"$f"
    done
    git add -A
    git commit -q -m base
  )
  echo "$dir $(git -C "$dir" rev-parse HEAD)"
}

# change_and_commit: in the given repository folder, changes the given files and commits them.
change_and_commit() {
  local dir="$1"
  shift
  (
    cd "$dir"
    for f in "$@"; do
      mkdir -p "$(dirname "$f")"
      echo two >>"$f"
    done
    git add -A
    git commit -q -m change
  )
}

# check: runs the script in the given repository folder with the given commit and compares its answer with the
# expected programs.
check() {
  local name="$1" dir="$2" before="$3" want="programs=[$4]" got
  got="$(cd "$dir" && "$script" "$before")"
  if [ "$got" = "$want" ]; then
    echo "ok   $name"
  else
    echo "FAIL $name: want $want, got $got"
    failures=$((failures + 1))
  fi
}

read -r dir base <<<"$(new_repo)"
check "no commit given builds every program" "$dir" "" "$engine,$rest"

read -r dir base <<<"$(new_repo)"
check "unknown commit builds every program" "$dir" "0000000000000000000000000000000000000000" "$engine,$rest"

read -r dir base <<<"$(new_repo)"
change_and_commit "$dir" docs/a.md README.md
check "docs only builds nothing" "$dir" "$base" ""

read -r dir base <<<"$(new_repo)"
change_and_commit "$dir" adapters/rest/a.go
check "rest adapter only builds rest" "$dir" "$base" "$rest"

read -r dir base <<<"$(new_repo)"
change_and_commit "$dir" engine/b.go
check "new engine file builds engine" "$dir" "$base" "$engine"

read -r dir base <<<"$(new_repo)"
change_and_commit "$dir" internal/a.go
check "shared code builds every program" "$dir" "$base" "$engine,$rest"

read -r dir base <<<"$(new_repo)"
change_and_commit "$dir" go.mod
check "go.mod builds every program" "$dir" "$base" "$engine,$rest"

read -r dir base <<<"$(new_repo)"
change_and_commit "$dir" deploy/docker/go.Dockerfile
check "image recipe builds every program" "$dir" "$base" "$engine,$rest"

[ "$failures" -eq 0 ]
