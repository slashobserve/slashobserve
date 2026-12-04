#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=scripts/redact.sh
. "$ROOT/scripts/redact.sh"

passed=0
failed=0

expect() {
  local name="$1" input="$2" want="$3" got
  got="$(printf '%s\n' "$input" | redact)"
  if [[ "$got" == "$want" ]]; then
    passed=$((passed + 1))
  else
    failed=$((failed + 1))
    printf 'FAIL %s\n  input: %s\n  want:  %s\n  got:   %s\n' "$name" "$input" "$want" "$got"
  fi
}

expect "credentials in a URL are hidden and the host kept" \
  'DATABASE_URL=postgres://slashobserve:hunter2@postgres:5432/db' \
  'DATABASE_URL=postgres://[redacted]@postgres:5432/db'
expect "every token prefix the server mints is hidden in any case" \
  'sok_AbC1-_x SOT_abc sob_1 soa_2 sor_3 soc_4 pub_5' \
  'sok_[redacted] SOT_[redacted] sob_[redacted] soa_[redacted] sor_[redacted] soc_[redacted] pub_[redacted]'
expect "words that only look like a token prefix are kept" \
  'sox_6 isok_7 republic_8' \
  'sox_6 isok_7 republic_8'
expect "a bearer token is hidden" \
  'curl -H "X: Bearer eyJ.abc-def~+/="' \
  'curl -H "X: Bearer [redacted]"'
expect "an authorization header loses its whole value" \
  'Authorization: Basic dXNlcjpwYXNz' \
  'Authorization: [redacted]'
expect "quoted header values are hidden inside their quotes" \
  "{\"authorization\": \"Bearer abc\", \"Cookie\": 'so_session=abc; other=1', \"x-api-key\": \"k\\\"ey\"}" \
  "{\"authorization\": \"[redacted]\", \"Cookie\": '[redacted]', \"x-api-key\": \"[redacted]\"}"
expect "a set-cookie header is hidden" \
  'set-cookie: so_session=abc; Path=/; HttpOnly' \
  'set-cookie: [redacted]'
expect "a session cookie written with a space is hidden" \
  'cookie so_session abcdef' \
  'cookie so_session [redacted]'
expect "a password flag is hidden in both spellings" \
  'psql --password secret --password=other' \
  'psql --password [redacted] --password [redacted]'
expect "secret-named settings are hidden whether quoted or not" \
  "password=hunter2 client_secret: abc DB_PASSWORD='p w' \"api_key\": \"xyz\" private-key=k access_key=a" \
  "password=[redacted] client_secret: [redacted] DB_PASSWORD='[redacted]' \"api_key\": \"[redacted]\" private-key=[redacted] access_key=[redacted]"
expect "token counts stay readable while a token value is hidden" \
  '{"input_tokens": 120, "output_tokens":5, "token": 4, "max_tokens": "x"}' \
  '{"input_tokens": 120, "output_tokens":5, "token": [redacted], "max_tokens": "[redacted]"}'
expect "an OAuth code in a query string is hidden and the rest kept" \
  'GET /callback?state=xyz&code=abc123#frag' \
  'GET /callback?state=xyz&code=[redacted]#frag'
expect "an already redacted value is left alone" \
  'token=[redacted] stays' \
  'token=[redacted] stays'
expect "a line with nothing secret is unchanged" \
  'GET /api/v1/dashboards 200 in 42 ms' \
  'GET /api/v1/dashboards 200 in 42 ms'

literal="$(REDACT_LITERAL='my.literal+value' bash -c '. "$1"; printf "x my.literal+value y\n" | redact' _ "$ROOT/scripts/redact.sh")"
if [[ "$literal" == 'x [redacted] y' ]]; then
  passed=$((passed + 1))
else
  failed=$((failed + 1))
  printf 'FAIL REDACT_LITERAL hides one more exact value\n  got: %s\n' "$literal"
fi

printf 'redact-test.sh: %d passed, %d failed\n' "$passed" "$failed"
((failed == 0))
