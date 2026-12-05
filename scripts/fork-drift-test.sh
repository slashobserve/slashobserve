#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

passed=0
failed=0

expect() {
  local name="$1" want_code="$2" want="$3" code=0 got
  shift 3
  got="$("$@" 2>&1)" || code=$?
  if [[ "$code" == "$want_code" && "$got" == "$want" ]]; then
    passed=$((passed + 1))
  else
    failed=$((failed + 1))
    printf 'FAIL %s\n  want (%s): %s\n  got  (%s): %s\n' "$name" "$want_code" "$want" "$code" "$got"
  fi
}

git_quiet() {
  git -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false "$@" >/dev/null
}

drift() {
  (cd "$TMP/fork" && bash "$ROOT/scripts/fork-drift.sh" "$@")
}

reset_fork() {
  git -C "$TMP/fork" reset --hard --quiet upstream/main
  git -C "$TMP/fork" clean -fdq
}

mkdir -p "$TMP/upstream/pkg" "$TMP/upstream/.github/workflows"
git -C "$TMP/upstream" init --quiet --initial-branch=main
echo core >"$TMP/upstream/pkg/core.go"
echo ci >"$TMP/upstream/.github/workflows/ci.yml"
git -C "$TMP/upstream" add -A
git_quiet -C "$TMP/upstream" commit -m base
git clone --quiet "$TMP/upstream" "$TMP/fork"
git -C "$TMP/fork" remote rename origin upstream

expect "a fork identical to upstream has no drift" 0 "fork-drift: no drift from upstream/main" drift

mkdir -p "$TMP/fork/ee/billing" "$TMP/fork/.github/workflows"
echo ee >"$TMP/fork/ee/billing/billing.go"
echo ee >"$TMP/fork/.github/workflows/ee-release.yml"
git -C "$TMP/fork" add -A
git_quiet -C "$TMP/fork" commit -m "add ee"
expect "files under ee/ and ee-* workflows are not drift" 0 "fork-drift: no drift from upstream/main" drift

echo changed >>"$TMP/fork/pkg/core.go"
git -C "$TMP/fork" add -A
git_quiet -C "$TMP/fork" commit -m "edit core"
expect "an edited core file is drift and is named" 1 $'fork-drift: these files differ from upstream/main and are neither under ee/ nor an ee-* workflow:\npkg/core.go' drift

reset_fork
echo more >"$TMP/fork/pkg/new.go"
git -C "$TMP/fork" add -A
git_quiet -C "$TMP/fork" commit -m "add core file"
expect "an added core file is drift" 1 $'fork-drift: these files differ from upstream/main and are neither under ee/ nor an ee-* workflow:\npkg/new.go' drift

reset_fork
echo changed >>"$TMP/fork/.github/workflows/ci.yml"
git -C "$TMP/fork" add -A
git_quiet -C "$TMP/fork" commit -m "edit ci"
expect "an edited upstream workflow is drift" 1 $'fork-drift: these files differ from upstream/main and are neither under ee/ nor an ee-* workflow:\n.github/workflows/ci.yml' drift

reset_fork
echo staged >>"$TMP/fork/pkg/core.go"
git -C "$TMP/fork" add -A
expect "an uncommitted change to a core file is drift" 1 $'fork-drift: these files differ from upstream/main and are neither under ee/ nor an ee-* workflow:\npkg/core.go' drift

reset_fork
echo changed >>"$TMP/fork/pkg/core.go"
git -C "$TMP/fork" add -A
git_quiet -C "$TMP/fork" commit -m "edit core"
git -C "$TMP/fork" branch release
expect "the upstream ref is a parameter" 0 "fork-drift: no drift from release" drift release
reset_fork
echo later >>"$TMP/upstream/pkg/core.go"
git -C "$TMP/upstream" add -A
git_quiet -C "$TMP/upstream" commit -m "upstream moves on"
git -C "$TMP/fork" fetch --quiet upstream
expect "an upstream change the fork has not merged is not drift" 0 "fork-drift: no drift from upstream/main" drift
git -C "$TMP/fork" merge --quiet --ff-only upstream/main

reset_fork
echo untracked >"$TMP/fork/pkg/untracked.go"
expect "a new core file not yet added is drift" 1 $'fork-drift: these files differ from upstream/main and are neither under ee/ nor an ee-* workflow:\npkg/untracked.go' drift

reset_fork
echo changed >>"$TMP/fork/pkg/core.go"
expect "a run from a subfolder still checks the whole fork" 1 $'fork-drift: these files differ from upstream/main and are neither under ee/ nor an ee-* workflow:\npkg/core.go' bash -c "cd '$TMP/fork/.github' && bash '$ROOT/scripts/fork-drift.sh'"

expect "a missing ref fails" 2 "fork-drift: no such ref nowhere" drift nowhere
expect "more than one ref prints the usage" 2 $'Usage: scripts/fork-drift.sh [upstream-ref]\nRun in the fork. Fails when a file outside ee/ and .github/workflows/ee-* differs from where the fork last merged upstream-ref (default upstream/main).' drift a b

printf 'fork-drift-test.sh: %d passed, %d failed\n' "$passed" "$failed"
((failed == 0))
