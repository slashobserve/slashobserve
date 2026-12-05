#!/usr/bin/env bash
set -euo pipefail

if [[ $# -gt 1 || "${1:-}" == -* ]]; then
  echo "Usage: scripts/fork-drift.sh [upstream-ref]" >&2
  echo "Run in the fork. Fails when a file outside ee/ and .github/workflows/ee-* differs from upstream-ref (default upstream/main)." >&2
  exit 2
fi

ref="${1:-upstream/main}"
paths=(. ':!ee' ':!.github/workflows/ee-*')

if ! git rev-parse --verify --quiet "$ref^{commit}" >/dev/null; then
  echo "fork-drift: no such ref $ref" >&2
  exit 2
fi

if git diff --quiet "$ref" -- "${paths[@]}"; then
  echo "fork-drift: no drift from $ref"
  exit 0
fi

echo "fork-drift: these files differ from $ref and are neither under ee/ nor an ee-* workflow:" >&2
git diff --name-only "$ref" -- "${paths[@]}" >&2
exit 1
