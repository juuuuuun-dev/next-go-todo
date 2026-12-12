#!/usr/bin/env bash
# Run go vet and go test for every Go package in the repo.
#
# `go vet ./...` fails on Next.js route directories such as app/api/todos/[id]
# ("malformed import path ... invalid char '['"). Directories whose path has
# characters invalid in Go import paths are checked by passing their files
# directly (command-line-arguments package) instead.
#
# Usage: go-check.sh [repo-root]   (defaults to the git toplevel)
set -u
root="${1:-$(git rev-parse --show-toplevel)}"
cd "$root" || exit 2

status=0
while IFS= read -r dir; do
  rel="${dir#./}"
  if [[ "$rel" =~ [][\(\)\ ] ]]; then
    files=("$dir"/*.go)
    label="$rel (files)"
    vet_args=("${files[@]}")
    test_args=("${files[@]}")
  else
    label="$rel"
    vet_args=("./$rel")
    test_args=("./$rel")
  fi
  if out=$(go vet "${vet_args[@]}" 2>&1); then
    echo "vet  OK   $label"
  else
    echo "vet  FAIL $label"; echo "$out" | sed 's/^/    /'; status=1
  fi
  if ls "$dir"/*_test.go >/dev/null 2>&1; then
    if out=$(go test "${test_args[@]}" 2>&1); then
      echo "test OK   $label"
    else
      echo "test FAIL $label"; echo "$out" | sed 's/^/    /'; status=1
    fi
  fi
done < <(find . -name '*.go' -not -path './node_modules/*' -not -path './.next/*' -exec dirname {} \; | sort -u)

exit $status
