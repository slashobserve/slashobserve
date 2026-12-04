#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

passed=0
failed=0
dirs=0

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

lint() {
  DOCS_DIR="$1" bash "$ROOT/scripts/docs-lint.sh"
}

docs() {
  dirs=$((dirs + 1))
  d="$TMP/$dirs"
  mkdir -p "$d"
}

page() {
  local file="$1"
  shift
  mkdir -p "$(dirname "$file")"
  printf '%s\n' "$@" >"$file"
}

repeat() {
  local count="$1" line="$2" i
  for ((i = 0; i < count; i++)); do
    printf '%s\n' "$line"
  done
}

FM=(--- 'title: A page' 'description: What the page covers.' ---)

docs
page "$d/guide/diagram.png" ''
page "$d/other.md" "${FM[@]}" '' 'Other.'
page "$d/guide/page.md" "${FM[@]}" '' \
  'One sentence on a line.' \
  'A sentence (with a parenthesis. Inside it) and `code. Here` and "a quote. Too".' \
  'See [the other page](../other.md#part), [a site](https://example.com/x.md), [here](#anchor) and [root](/docs/x.md).' \
  'A [plain file](missing.txt) is not checked, and neither is `[code](missing.md)`.' \
  '![A diagram](diagram.png "Title")' \
  '[other]: <../other.md>' \
  '' \
  '## Section' \
  '' \
  '- A list item. With two sentences.' \
  '  continued in the item.' \
  '1. A numbered item. Also fine.' \
  '' \
  '| Table. | Cells. |' \
  '> Quoted.' \
  '' \
  '```sh' \
  '# a comment. Not a heading' \
  '![](not-checked.png)' \
  '```'
expect "a page that follows every rule passes silently" 0 '' lint "$d"

docs
page "$d/page.md" --- 'title: A — title' 'description: D.' --- '' 'A dash – here.' 'And — here.'
expect "an em or en dash is reported on every line, front matter included" 1 \
  "$d/page.md:2: em or en dash
$d/page.md:6: em or en dash
$d/page.md:7: em or en dash" lint "$d"

docs
page "$d/page.md" "${FM[@]}" '' '# Title' '' '#Not a heading.'
expect "a level 1 heading is reported" 1 "$d/page.md:6: level 1 heading" lint "$d"

docs
page "$d/a.png" ''
page "$d/page.md" "${FM[@]}" '' '![](a.png) and ![ ](a.png) and ![ok](a.png)'
expect "each image without alt text is reported" 1 \
  "$d/page.md:6: image without alt text
$d/page.md:6: image without alt text" lint "$d"

docs
page "$d/page.md" "${FM[@]}" '' \
  '[a](gone.md#part) and [b](<sub/gone.md>)' \
  '![Shot](shot.PNG?raw=1)' \
  '[c](pic.jpg "Caption") and [d](logo.svg)' \
  '[ref]: ../gone.md'
expect "links to missing pages and images are reported without their fragment, query or title" 1 \
  "$d/page.md:6: broken link gone.md
$d/page.md:6: broken link sub/gone.md
$d/page.md:7: broken link shot.PNG
$d/page.md:8: broken link pic.jpg
$d/page.md:8: broken link logo.svg
$d/page.md:9: broken link ../gone.md" lint "$d"

docs
page "$d/page.md" "${FM[@]}" '' "$(repeat 8 'Line.')" '' "$(repeat 9 'Line.')" '' '- list' "$(repeat 20 '  item')"
expect "a paragraph over eight lines is reported at its first line, and lists do not count" 1 \
  "$d/page.md:15: paragraph of 9 lines (max 8)" lint "$d"

docs
page "$d/page.md" "${FM[@]}" '' "$(repeat 9 'Line.')"
expect "a long paragraph at the end of the file is reported" 1 "$d/page.md:6: paragraph of 9 lines (max 8)" lint "$d"

docs
page "$d/page.md" "${FM[@]}" '' "$(repeat 4 'Line.')" '## Heading' "$(repeat 4 'Line.')" '```' "$(repeat 4 'code')" '```' "$(repeat 4 'Line.')"
expect "headings and fences end a paragraph" 0 '' lint "$d"

docs
page "$d/page.md" "${FM[@]}" '' "$(repeat 61 '- item')"
expect "a page of more than 60 body lines needs a ## heading" 1 \
  "$d/page.md:1: no ## heading in a page of 61 lines (max 60)" lint "$d"

docs
page "$d/a.md" "${FM[@]}" '' "$(repeat 60 '- item')"
page "$d/b.md" "${FM[@]}" '' '## Section' "$(repeat 80 '- item')"
expect "a page of 60 body lines or one with a ## heading passes" 0 '' lint "$d"

docs
page "$d/page.md" "${FM[@]}" '' 'Two sentences. On one line.' 'Ends with e.g. lowercase.' 'Version 1.2 is fine.' 'Question? Also fine.' \
  '- An item' '  continued. On a second line.' '' '> Quoted. Twice.'
expect "a second sentence after a full stop is reported, in list continuations and quotes too" 1 \
  "$d/page.md:6: more than one sentence on the line
$d/page.md:11: more than one sentence on the line
$d/page.md:13: more than one sentence on the line" lint "$d"

docs
page "$d/title.md" --- 'title: T' --- '' 'Body.'
page "$d/description.md" --- 'title:' 'description: D.' --- '' 'Body.'
page "$d/none.md" 'Body.'
expect "a page without a title or description is reported at line 1" 1 \
  "$d/description.md:1: front matter has no title
$d/none.md:1: front matter has no title
$d/none.md:1: front matter has no description
$d/title.md:1: front matter has no description" lint "$d"

docs
page "$d/page.md" --- 'title: T' 'description: D.' '' '# Heading'
expect "unclosed front matter is reported at the last line and hides the other rules" 1 \
  "$d/page.md:5: unclosed front matter" lint "$d"

docs
page "$d/b.md" "${FM[@]}" '' '# B'
page "$d/a/z.md" "${FM[@]}" '' '# Z'
page "$d/notes.txt" '# Not Markdown. At all'
expect "every Markdown file is linted in sorted order and others are skipped" 1 \
  "$d/a/z.md:6: level 1 heading
$d/b.md:6: level 1 heading" lint "$d"

docs
page "$d/notes.txt" 'Text.'
expect "a directory without Markdown fails" 1 "docs-lint: no Markdown files under $d" lint "$d"

docs
page "$d/page.md" "${FM[@]}" '' 'Fine.'
expect "the directory can be given from any working directory" 0 '' bash -c 'cd / && DOCS_DIR="$1" bash "$2"' _ "$d" "$ROOT/scripts/docs-lint.sh"

printf 'docs-lint-test.sh: %d passed, %d failed\n' "$passed" "$failed"
((failed == 0))
