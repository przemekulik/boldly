#!/usr/bin/env bash
# changed-programs.sh: says which programs' images CI must build, as one line for GitHub's step outputs:
#   programs=[{"name":"engine","path":"./engine/cmd/engine"}]
#
# Usage: changed-programs.sh [commit]
# Compares that commit (CI passes the newest commit whose run succeeded, so its images exist) with the current one.
# Without a commit, or with one git doesn't know (e.g. one removed from the history), every program is built.
# Runs locally too, e.g. `.github/scripts/changed-programs.sh HEAD~3` shows what the last three commits would build.

set -euo pipefail # stop at the first failing command, unset variable or failing pipe part

# Paths every Go program uses: a change here rebuilds every image.
shared="internal/ gen/ go.mod go.sum deploy/docker/"

# One line per program: its name, its main package, then the paths whose change rebuilds its image.
# A new program adds one line here.
programs=(
  "engine ./engine/cmd/engine engine/ $shared"
  "rest ./adapters/rest/cmd/rest adapters/rest/ $shared"
)

before="${1:-}"
build_all=false
if [ -z "$before" ] || ! git cat-file -e "$before^{commit}" 2>/dev/null; then
  build_all=true
else
  changed="$(git diff --name-only "$before" HEAD)"
fi

json=""
for line in "${programs[@]}"; do
  read -r name path watched <<<"$line" # the first two words, then the rest of the line
  build=$build_all
  if [ "$build" = false ]; then
    while IFS= read -r file; do
      for prefix in $watched; do
        # A file matches if its path starts with the watched one: a folder (engine/) or the file itself (go.mod).
        if [[ "$file" == "$prefix"* ]]; then
          build=true
        fi
      done
    done <<<"$changed"
  fi
  if [ "$build" = true ]; then
    json="${json:+$json,}{\"name\":\"$name\",\"path\":\"$path\"}"
  fi
done

echo "programs=[$json]"
