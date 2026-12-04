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

notes() {
  bash "$ROOT/scripts/release-notes.sh" "$@"
}

tags() {
  bash "$ROOT/scripts/release-tags.sh" "$@"
}

cat >"$TMP/CHANGELOG.md" <<'EOF'
# Changelog

## [Unreleased]

- Next thing.

## [0.2.0] - 2026-11-20

### Added

- Investigations.
- Code Mode.


## [0.1.0] - 2026-10-01

- First release.

[Unreleased]: https://example.com/compare/v0.2.0...HEAD
[0.2.0]: https://example.com/compare/v0.1.0...v0.2.0
EOF

expect "the notes are the section of the tag without its trailing blank lines" 0 $'### Added\n\n- Investigations.\n- Code Mode.' notes v0.2.0 "$TMP/CHANGELOG.md"
expect "the last section ends at the link definitions" 0 '- First release.' notes v0.1.0 "$TMP/CHANGELOG.md"
expect "a prerelease uses the section of its release" 0 $'### Added\n\n- Investigations.\n- Code Mode.' notes v0.2.0-rc.1 "$TMP/CHANGELOG.md"
expect "a prerelease of an unwritten release uses Unreleased" 0 '- Next thing.' notes v0.3.0-rc.1 "$TMP/CHANGELOG.md"
expect "a release without a section fails" 1 "release-notes.sh: no section for 0.3.0 in $TMP/CHANGELOG.md" notes v0.3.0 "$TMP/CHANGELOG.md"
expect "the changelog defaults to CHANGELOG.md in the working directory" 0 '- First release.' bash -c 'cd "$1" && bash "$2" v0.1.0' _ "$TMP" "$ROOT/scripts/release-notes.sh"
expect "the notes need a tag" 1 "$ROOT/scripts/release-notes.sh: line 4: 1: usage: release-notes.sh vX.Y.Z[-prerelease] [CHANGELOG.md]" notes

expect "a release is tagged with its version, its minor line and latest" 0 $'1.12.3\n1.12\nlatest' tags v1.12.3
expect "a prerelease is tagged with its version only" 0 '0.2.0-rc.1' tags v0.2.0-rc.1
for tag in 0.2.0 v0.2 v01.2.3 v1.2.3-rc_1 v1.2.3+build; do
  expect "$tag is not a release tag" 1 "release-tags.sh: $tag is not a vMAJOR.MINOR.PATCH[-prerelease] tag" tags "$tag"
done
expect "the tags need a tag" 1 "$ROOT/scripts/release-tags.sh: line 4: 1: usage: release-tags.sh vX.Y.Z[-prerelease]" tags

printf 'release-scripts-test.sh: %d passed, %d failed\n' "$passed" "$failed"
((failed == 0))
