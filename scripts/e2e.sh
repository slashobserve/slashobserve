#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT="${SLASHOBSERVE_E2E_PROJECT:-slashobserve-e2e}"
PORT="${SLASHOBSERVE_E2E_PORT:-18080}"
BASE_URL="http://localhost:${PORT}"
export SLASHOBSERVE_HOST_PORT="$PORT"
DEX_PORT="${SLASHOBSERVE_E2E_DEX_PORT:-15556}"
export SLASHOBSERVE_DEX_HOST_PORT="$DEX_PORT"
export SLASHOBSERVE_PROMETHEUS_HOST_PORT="${SLASHOBSERVE_E2E_PROMETHEUS_PORT:-19090}"
export ASTRONOMY_SHOP_HOST_PORT="${SLASHOBSERVE_E2E_SHOP_PORT:-18081}"
export SLASHOBSERVE_API_CONTRACT_CHECK=true
export SLASHOBSERVE_LLM_PROVIDER=replay
export SLASHOBSERVE_SERVICE_ACCOUNTS_FILE=
export ASTRONOMY_PROJECT="$PROJECT"
export ASTRONOMY_STATE_DIR="$ROOT/deploy/astronomy/.state/$PROJECT"
export ASTRONOMY_COMPOSE_FILES="$ROOT/deploy/astronomy/compose.e2e.yaml"
ASTRONOMY="$ROOT/scripts/astronomy.sh"

curl() { command curl --max-time 10 "$@"; }

# shellcheck source=scripts/redact.sh
. "$ROOT/scripts/redact.sh"

redact() {
  REDACT_LITERAL="${API_TOKEN:-}" perl -pe "$REDACT_PERL"
}

pass() { printf 'PASS  %s\n' "$1"; }
fail() {
  printf 'FAIL  %s\n' "$(printf '%s' "$1" | redact)" >&2
  exit 1
}

PREBUILT=0
if [[ -n "${SLASHOBSERVE_IMAGE:-}" ]]; then
  PREBUILT=1
  ASTRONOMY_COMPOSE_FILES="$ASTRONOMY_COMPOSE_FILES:$ROOT/deploy/astronomy/compose.prebuilt.yaml"
else
  export SLASHOBSERVE_IMAGE="slashobserve-e2e:local"
fi
BOOT_TIMEOUT=900

usage() {
  cat <<EOF
Usage: scripts/e2e.sh [run|warm|up|browser|down|logs]

  warm     reset the isolated ${PROJECT} compose stack, which runs the Astronomy
           Shop of deploy/astronomy, and start every service except the server,
           without waiting for health, then return; 'run', 'up' and 'browser'
           adopt that stack within ${WARM_MAX_AGE}s instead of resetting it, so
           the shop's telemetry accumulates while the server image is built
  run      reset the isolated ${PROJECT} compose stack, boot it and run the API
           checks against it (default); the stack is left running
  up       adopt a warm stack, or reuse the running, healthy ${PROJECT} stack, or reset and boot one,
           as soon as Prometheus holds the shop's span metrics and ClickHouse
           holds logs and traces; reuse does not rebuild, so rerun 'run' after
           code changes
  browser  'up', then run the Playwright suite in web/e2e against it
  down     tear the stack down, including volumes
  logs     print the stack's container logs

Environment:
  SLASHOBSERVE_E2E_PROJECT          compose project of the e2e stack (default slashobserve-e2e)
  SLASHOBSERVE_E2E_PORT             host port of the e2e server (default 18080)
  SLASHOBSERVE_E2E_DEX_PORT         host port of the e2e Dex (default 15556)
  SLASHOBSERVE_E2E_PROMETHEUS_PORT  host port of the e2e Prometheus (default 19090)
  SLASHOBSERVE_E2E_SHOP_PORT        host port of the e2e shop, its Jaeger UI and its flag UI (default 18081)
  SLASHOBSERVE_IMAGE                run this prebuilt server image instead of building the checkout

Requirements: docker with compose v2.24.4+, git, curl, jq, openssl, perl; 'browser' also needs bun and web dependencies.
EOF
}

COMPOSE_CMD=("$ASTRONOMY" compose)

read -r -d '' BOUNDED_PERL <<'PERL' || true
my $secs = shift @ARGV;
my $pid = fork();
defined $pid or exit 125;
if ($pid == 0) {
  setpgrp(0, 0);
  exec { $ARGV[0] } @ARGV;
  print STDERR "cannot run $ARGV[0]: $!\n";
  exit 127;
}
setpgrp($pid, $pid);
my ($timed_out, $interrupted, $escalated) = (0, 0, 0);
my $stop = sub {
  kill($escalated++ ? 'KILL' : 'TERM', -$pid);
  alarm 5;
};
$SIG{ALRM} = sub { $timed_out = 1 unless $interrupted; $stop->() };
my %signo = (HUP => 1, INT => 2, TERM => 15);
for my $name (keys %signo) {
  $SIG{$name} = sub { return if $interrupted; $interrupted = $signo{$name}; $stop->() unless $escalated };
}
alarm $secs;
my $reaped;
do { $reaped = waitpid($pid, 0) } while ($reaped == -1 && $!{EINTR});
my $status = $?;
select(undef, undef, undef, 0.1) while $escalated && kill(0, -$pid);
exit(128 + $interrupted) if $interrupted;
exit 124 if $timed_out && $status != 0;
exit($status & 127 ? 128 + ($status & 127) : $status >> 8);
PERL

CHILD_PID=""
foreground() {
  local rc=0
  "$@" 9>&- &
  CHILD_PID=$!
  wait "$CHILD_PID" || rc=$?
  CHILD_PID=""
  return "$rc"
}

bounded() {
  foreground perl -e "$BOUNDED_PERL" "$@"
}

grouped() {
  bounded 0 "$@"
}

EXEC_TIMEOUT=60
PS_TIMEOUT=30
LOGS_TIMEOUT=30
TIMED_OUT=124

compose_exec() {
  bounded "$EXEC_TIMEOUT" "${COMPOSE_CMD[@]}" exec -T "$@" </dev/null
}

compose_ps() {
  bounded "$PS_TIMEOUT" "${COMPOSE_CMD[@]}" ps "$@" </dev/null
}

compose_logs() {
  bounded "$LOGS_TIMEOUT" "${COMPOSE_CMD[@]}" logs --no-color "$@" </dev/null 2>&1
}

dump_logs() {
  compose_logs --tail "$1" >"$OUT_FILE" || true
  redact <"$OUT_FILE" >&2
}

LOGS_ALL_TIMEOUT=120

all_logs() {
  local rc=0
  LOGS_TIMEOUT="$LOGS_ALL_TIMEOUT" compose_logs --timestamps >"$OUT_FILE" || rc=$?
  redact <"$OUT_FILE"
  if ((rc == TIMED_OUT)); then echo "docker compose logs timed out after ${LOGS_ALL_TIMEOUT}s" >&2; fi
  return "$rc"
}

PROM_URL="http://localhost:${SLASHOBSERVE_PROMETHEUS_HOST_PORT}"
SHOP_URL="http://localhost:${ASTRONOMY_SHOP_HOST_PORT}"
FAULT_FLAG=paymentFailure

prom_query() {
  foreground command curl -fsS --max-time 5 -o "$TMP/prom.body" "$PROM_URL/api/v1/query" --data-urlencode "query=$1"
}

prom_scalar() {
  prom_query "scalar($1)" || return 0
  sed -nE 's/.*"result":\[[^,]*,"([^"]*)"\].*/\1/p' "$TMP/prom.body" || true
}

ch() {
  local rc=0
  compose_exec clickhouse /usr/bin/clickhouse client --connect_timeout=5 --receive_timeout=10 \
    --user slashobserve_ro --password slashobserve --query "$1" || rc=$?
  if ((rc == TIMED_OUT)); then echo "docker compose exec clickhouse timed out after ${EXEC_TIMEOUT}s" >&2; fi
  return "$rc"
}

OUT_FILE=""
ERR_FILE=""
LAST=""
LAST_ERR=""

capture() {
  local var="$1" rc=0
  shift
  "$@" >"$OUT_FILE" 2>"$ERR_FILE" || rc=$?
  printf -v "$var" '%s' "$(<"$OUT_FILE")"
  LAST_ERR="$(tail -3 "$ERR_FILE" | redact | cut -c1-300)"
  return "$rc"
}

above() { awk -v v="$1" -v t="$2" 'BEGIN { exit !(v + 0 > t + 0) }'; }
at_least() { awk -v v="$1" -v t="$2" 'BEGIN { exit !(v + 0 >= t + 0) }'; }
prom_positive() { prom_above "$1" 0; }
prom_above() { capture LAST prom_scalar "$1" || true; above "$LAST" "$2"; }
prom_at_least() { capture LAST prom_scalar "$1" || true; at_least "$LAST" "$2"; }
ch_is() { capture LAST ch "$1" || true; [[ "$LAST" == "$2" ]]; }
poll_try() {
  local timeout="$1" interval="$2"
  shift 2
  local deadline=$((SECONDS + timeout))
  LAST=""
  LAST_ERR=""
  until "$@"; do
    ((SECONDS < deadline)) || return 1
    foreground sleep "$interval"
  done
}

poll() {
  local timeout="$1" desc="$2" detail=""
  shift 2
  poll_try "$timeout" 2 "$@" && return 0
  dump_logs 50
  if [[ -n "$LAST_ERR" ]]; then detail=", last error: ${LAST_ERR}"; fi
  fail "$desc (not true after ${timeout}s, last observed: '${LAST}'${detail})"
}

logs_and_traces_present() {
  ch_is "SELECT (SELECT count() FROM otel.otel_logs) > 0 AND (SELECT count() FROM otel.otel_traces) > 0" 1
}

SHOP_SERVICES_MIN=10

shop_post() {
  foreground command curl -s --max-time 30 -o /dev/null -w '%{http_code}' -X POST "$SHOP_URL$1" -H 'content-type: application/json' -d "$2"
}

place_order() {
  local user="e2e-$RANDOM$RANDOM" product=OLJCESPC7Z
  shop_post /api/cart "{\"item\":{\"productId\":\"$product\",\"quantity\":1},\"userId\":\"$user\"}" >/dev/null || true
  shop_post /api/checkout "{\"userId\":\"$user\",\"email\":\"e2e@example.com\",\"address\":{\"streetAddress\":\"1600 Amphitheatre Parkway\",\"zipCode\":\"94043\",\"city\":\"Mountain View\",\"state\":\"CA\",\"country\":\"United States\"},\"userCurrency\":\"USD\",\"creditCard\":{\"creditCardNumber\":\"4432-8015-6152-0454\",\"creditCardExpirationMonth\":1,\"creditCardExpirationYear\":2039,\"creditCardCvv\":672}}" || true
}

checkout_metrics_present() {
  if prom_positive 'count(traces_span_metrics_calls_total{service_name="checkout",span_name="oteldemo.CheckoutService/PlaceOrder"})'; then return 0; fi
  place_order >/dev/null
  return 1
}

service_exported_thrice() {
  prom_above "max(count_over_time(traces_span_metrics_calls_total{service_name=\"$1\",span_kind=\"SPAN_KIND_SERVER\"}[5m]))" 2
}

shop_metrics_present() {
  prom_at_least 'count(count by (service_name) (traces_span_metrics_calls_total))' "$SHOP_SERVICES_MIN" \
    && checkout_metrics_present \
    && service_exported_thrice frontend \
    && service_exported_thrice checkout \
    && service_exported_thrice payment
}

wait_for_data() {
  poll 300 "Prometheus holds the shop's span metrics" shop_metrics_present
  pass "Prometheus holds the shop's span metrics"
  poll 180 "ClickHouse has log and trace rows" logs_and_traces_present
  pass "ClickHouse has log and trace rows"
}

is_ready() { capture LAST foreground command curl -fsS --max-time 3 "$BASE_URL/readyz"; }

stack_reusable() {
  local running rc=0
  capture running compose_ps --status running -q server || rc=$?
  ((rc != TIMED_OUT)) || fail "docker compose ps timed out after ${PS_TIMEOUT}s"
  [[ -n "$running" ]] && is_ready
}

warm_state() {
  local state="" stamp=""
  [[ -f "$WARM_MARKER" ]] && read -r state stamp <"$WARM_MARKER" || true
  printf '%s %s' "$state" "$stamp"
}

warm_pending() {
  local state stamp
  read -r state stamp <<<"$(warm_state)"
  [[ "$state" == pending && "$stamp" =~ ^[0-9]+$ ]] && kill -0 "$stamp" 2>/dev/null
}

warm_ready() {
  local state stamp
  read -r state stamp <<<"$(warm_state)"
  [[ "$state" == ready ]]
}

take_warm() {
  local state stamp running="" server=""
  read -r state stamp <<<"$(warm_state)"
  rm -f "$WARM_MARKER"
  [[ "$state" == ready && "$stamp" =~ ^[0-9]+$ ]] && (($(date +%s) - stamp <= WARM_MAX_AGE)) || return 1
  capture running compose_ps --status running -q prometheus || return 1
  capture server compose_ps --all -q server || return 1
  [[ -n "$running" && -z "$server" ]]
}

warm_services() {
  local names
  capture names bounded "$PS_TIMEOUT" "${COMPOSE_CMD[@]}" config --services </dev/null || fail "docker compose config failed ($LAST_ERR)"
  grep -vx server <<<"$names"
}

prepare_stack() {
  grouped "$ASTRONOMY" prepare || fail "the Astronomy Shop files could not be prepared"
  "$ASTRONOMY" flag "$FAULT_FLAG" off >/dev/null 2>&1 || true
}

stop_stack() {
  grouped "$ASTRONOMY" down --volumes >/dev/null 2>&1 || true
}

warm() {
  local services=()
  printf 'pending %s\n' "$$" >"$WARM_MARKER"
  stop_stack
  prepare_stack
  mapfile -t services < <(warm_services)
  ((${#services[@]} > 0)) || { rm -f "$WARM_MARKER"; fail "docker compose config listed no services"; }
  if ! grouped "${COMPOSE_CMD[@]}" up -d --no-build "${services[@]}"; then
    rm -f "$WARM_MARKER"
    dump_logs 200
    fail "the warm services did not start"
  fi
  printf 'ready %s\n' "$(date +%s)" >"$WARM_MARKER"
  pass "warm stack started without the server (${#services[@]} services)"
}

boot() {
  if take_warm; then
    echo "Adopting the warm $PROJECT stack"
    prepare_stack
  else
    stop_stack
    prepare_stack
  fi
  if ((PREBUILT == 0)); then
    grouped "${COMPOSE_CMD[@]}" build server || fail "the server image did not build"
  fi
  if ! grouped "${COMPOSE_CMD[@]}" up -d --no-build --remove-orphans --wait --wait-timeout "$BOOT_TIMEOUT"; then
    dump_logs 200
    fail "stack did not become healthy"
  fi
  if poll_try 60 1 is_ready; then
    wait_for_data
    return 0
  fi
  fail "server ready ($BASE_URL/readyz did not return 200)"
}

FIXTURES="$ROOT/e2e/fixtures"
DEX_URL="http://localhost:${DEX_PORT}"
RUN_TIMEOUT=120
STATUS=""
AUTH=()
ADMIN_JAR=""
ADMIN_KEY=""
EDITOR_KEY=""
RUN_ID=""
RUN=""
E2E_DASHBOARD=""
PROXY_DASHBOARD=""
RED_DASHBOARD=""
FAULT_SET=0

request() {
  local method="$1" path="$2" data="${3-}" args
  shift $(($# < 3 ? $# : 3))
  args=(-sS -o "$TMP/body" -D "$TMP/headers" -w '%{http_code}' -X "$method")
  if [[ -n "$data" ]]; then args+=(-H 'content-type: application/json' --data-binary "$data"); fi
  STATUS="$(curl "${args[@]}" ${AUTH[@]+"${AUTH[@]}"} "$@" "$BASE_URL$path" 2>"$TMP/curl.err")" || STATUS=000
}

as_key() { AUTH=(-H "Authorization: Bearer $1"); }
as_session() { AUTH=(-b "$1" -H "Origin: $BASE_URL"); }
as_nobody() { AUTH=(); }

field() { jq -r "$1" "$TMP/body" 2>/dev/null || true; }
header() { tr -d '\r' <"$TMP/headers" | sed -nE "s/^$1: (.*)$/\1/Ip" | tail -1; }
body_head() { head -c 600 "$TMP/body" 2>/dev/null || true; }

expect_status() {
  [[ "$STATUS" == "$1" ]] || fail "$2: expected HTTP $1, got $STATUS: $(body_head)"
}

expect_error() {
  expect_status "$1" "$3"
  [[ "$(field .code)" == "$2" ]] || fail "$3: expected code $2: $(body_head)"
}

expect_json() {
  jq -e "$1" "$TMP/body" >/dev/null 2>&1 || fail "$2: $(body_head)"
}

sign_in() {
  local jar="$1" email="$2" location form
  rm -f "$jar"
  location="$(curl -sS -c "$jar" -b "$jar" -o /dev/null -w '%{redirect_url}' "$BASE_URL/api/v1/auth/login?return_to=/")" || return 1
  [[ "$location" == "$DEX_URL/dex/auth?"* ]] || return 1
  curl -sS -c "$jar" -b "$jar" -L -o "$TMP/dex.html" "$location" || return 1
  form="$(sed -nE 's/.*<form method="post" action="([^"]+)".*/\1/p' "$TMP/dex.html" | sed 's/&amp;/\&/g')"
  [[ -n "$form" ]] || return 1
  curl -sS -c "$jar" -b "$jar" -L -o /dev/null -w '%{url_effective}' \
    --data-urlencode "login=$email" --data-urlencode password=password "$DEX_URL$form"
}

new_key() {
  local name="$1" role="$2" account
  as_session "$ADMIN_JAR"
  request POST /api/v1/service-accounts "{\"name\":\"$name\"}"
  expect_status 201 "an Admin creates the service account $name"
  account="$(field .id)"
  if [[ "$role" != editor ]]; then
    request PATCH "/api/v1/service-accounts/$account" "{\"role\":\"$role\"}"
    expect_status 200 "an Admin makes $name an $role"
  fi
  request POST "/api/v1/service-accounts/$account/keys" '{"name":"e2e"}'
  expect_status 201 "an Admin creates a key for $name"
}

check_sign_in() {
  local final jar="$TMP/editor.jar" account key
  as_nobody
  request GET /api/v1/me
  expect_status 401 "an anonymous /me"
  [[ "$(header www-authenticate)" == Bearer* ]] || fail "a 401 carries a Bearer challenge"
  pass "an anonymous request is refused with a Bearer challenge"

  ADMIN_JAR="$TMP/admin.jar"
  final="$(sign_in "$ADMIN_JAR" admin@example.com)" || fail "admin@example.com could not finish the Dex sign-in"
  [[ "$final" == "$BASE_URL/" ]] || fail "admin@example.com signs in and returns to /, not $final"
  as_session "$ADMIN_JAR"
  request GET /api/v1/me
  expect_status 200 "/me with the Admin's session"
  expect_json '.kind == "user" and .email == "admin@example.com" and .role == "admin"' "the session is admin@example.com's, an Admin"
  pass "admin@example.com signs in through Dex as an Admin"

  final="$(sign_in "$TMP/outsider.jar" outsider@example.org)" || fail "outsider@example.org could not finish the Dex sign-in"
  [[ "$final" == "$BASE_URL/login?error="* ]] || fail "outsider@example.org is sent to the login error page, not $final"
  as_session "$TMP/outsider.jar"
  request GET /api/v1/me
  expect_status 401 "/me after a refused sign-in"
  pass "a person outside the allowed email domains is refused"

  AUTH=(-b "$ADMIN_JAR" -H 'Origin: http://evil.example')
  request POST /api/v1/folders '{"title":"e2e cross-origin"}'
  expect_error 403 csrf_rejected "a cookie mutation from another origin"
  pass "a cookie-authenticated mutation from another origin is refused"

  new_key "e2e-admin-$RUN_ID" admin
  ADMIN_KEY="$(field .token)"
  API_TOKEN="$ADMIN_KEY"
  new_key "e2e-editor-$RUN_ID" editor
  EDITOR_KEY="$(field .token)"
  as_key "$ADMIN_KEY"
  request GET /api/v1/me
  expect_status 200 "/me with an Admin key"
  expect_json '.kind == "service_account" and .role == "admin"' "the key acts as its service account"
  pass "a service-account key authenticates as its account and role"

  request POST /api/v1/service-accounts '{"name":"e2e-by-key"}'
  expect_status 403 "a key creating a service account"
  pass "a key cannot manage service accounts, whatever its role"

  new_key "e2e-revoked-$RUN_ID" viewer
  account="$(field .key.service_account_id)"
  key="$(field .token)"
  as_session "$ADMIN_JAR"
  request DELETE "/api/v1/service-accounts/$account/keys/$(field .key.id)"
  [[ "$STATUS" == 204 || "$STATUS" == 200 ]] || fail "an Admin revokes a key: got $STATUS: $(body_head)"
  as_key "$key"
  request GET /api/v1/me
  expect_status 401 "/me with a revoked key"
  pass "a revoked key is refused"

  final="$(sign_in "$jar" editor@example.com)" || fail "editor@example.com could not finish the Dex sign-in"
  [[ "$final" == "$BASE_URL/" ]] || fail "editor@example.com signs in and returns to /, not $final"
  as_session "$jar"
  request GET /api/v1/me
  expect_json '.role == "editor"' "editor@example.com signs in as an Editor"
  request POST /api/v1/auth/logout
  expect_status 204 "sign-out"
  request GET /api/v1/me
  expect_status 401 "/me after sign-out"
  pass "signing out ends the session"
}

STORES=(prom prom_tight ch ch_tight loki tempo)

stores_healthy() {
  local stores
  stores="$(printf '"%s",' "${STORES[@]}")"
  request GET /api/v1/datasources
  LAST="$(field "[.datasources[] | select(.healthy | not) | .uid] | join(\",\")")"
  [[ "$STATUS" == 200 ]] &&
    jq -e "[.datasources[] | select(.uid | IN(${stores%,})) | select(.healthy)] | length == ${#STORES[@]}" "$TMP/body" >/dev/null
}

explore() {
  request POST "/api/v1/datasources/$1/query" "$(jq -nc --arg q "$2" --arg kind "$3" --arg from "$4" '{query: $q, kind: $kind, from: $from, to: "now"}')"
}

explore_has() {
  explore "$1" "$2" "$3" "$4"
  LAST="$STATUS $(body_head | cut -c1-200)"
  [[ "$STATUS" == 200 ]] && jq -e "$5" "$TMP/body" >/dev/null 2>&1
}

check_datasources() {
  as_key "$ADMIN_KEY"
  poll 60 "every datasource of the stack is healthy" stores_healthy
  pass "every datasource of the stack is healthy (${STORES[*]})"

  if grep -Eq 'prometheus:9090|clickhouse:9000|loki:3100|tempo:3200|slashobserve_ro|passwordEnv' "$TMP/body"; then
    fail "the datasource list leaks a connection detail: $(body_head)"
  fi
  pass "the datasource list holds no connection detail"

  poll 60 "Prometheus answers a range query of the shop's request rate" explore_has prom \
    'sum(rate(traces_span_metrics_calls_total{service_name="frontend",span_kind="SPAN_KIND_SERVER"}[$__rate_interval]))' range now-15m \
    '[.frames[0].fields[] | select(.name == "Value") | .values[] | select(. != null and . > 0)] | length > 0'
  pass "Prometheus answers a range query of the shop's request rate through the server"
  poll 60 "ClickHouse holds spans of the checkout and payment services" explore_has ch \
    'SELECT ServiceName, count() AS n FROM otel_traces WHERE $__timeFilter(Timestamp) GROUP BY ServiceName' instant now-15m \
    '[.frames[0].fields[] | select(.name == "ServiceName") | .values[]] | index("checkout") != null and index("payment") != null'
  pass "ClickHouse answers a SQL query over the shop's spans through the server"
  poll 120 "Loki holds the frontend's log lines" explore_has loki '{service_name="frontend"}' instant now-15m '.meta.rows > 0'
  pass "Loki answers a LogQL query over the shop's logs through the server"
  poll 120 "Tempo holds checkout traces" explore_has tempo '{resource.service.name="checkout"}' instant now-15m '.meta.rows > 0'
  pass "Tempo answers a TraceQL search over the shop's traces through the server"
}

create_dashboard() {
  request POST /api/v1/dashboards "@$1"
  expect_status 201 "create a dashboard from $(basename "$1")"
}

with_parent() {
  jq -c --argjson parent "$2" '. + {parent_version: $parent}' "$1"
}

check_dashboards() {
  local id fixture code
  as_key "$ADMIN_KEY"
  create_dashboard "$FIXTURES/api/dashboard-valid.json"
  id="$(field .dashboard.id)"
  [[ "$(header location)" == "/api/v1/dashboards/$id" ]] || fail "a new dashboard's Location names it"
  expect_json '.version.version == 1 and .dashboard.folder.general and (.version.unverified.panels | length == 0)' "a new dashboard is version 1 in General, verified"
  pass "a key creates a verified dashboard in General"
  E2E_DASHBOARD="$id"

  request POST "/api/v1/dashboards/$id/versions" "$(with_parent "$FIXTURES/api/dashboard-v2.json" 1)"
  expect_status 201 "save version 2"
  expect_json '.version.version == 2' "the save is version 2"
  request POST "/api/v1/dashboards/$id/versions" "$(with_parent "$FIXTURES/api/dashboard-v2.json" 1)"
  expect_status 200 "repeat the save of version 2"
  [[ "$(header idempotent-replay)" == true ]] || fail "a repeated save answers Idempotent-Replay: true"
  pass "a save makes version 2 and its exact repeat replays it"

  request POST "/api/v1/dashboards/$id/versions" "$(with_parent "$FIXTURES/api/dashboard-valid.json" 1)"
  expect_error 409 version_conflict "a save on a stale parent"
  expect_json '.latest_version == 2' "the conflict names the latest version"
  pass "a save on a stale parent is a version conflict naming the latest version"

  request POST "/api/v1/dashboards/$id/versions/1/restore" '{"parent_version":2}'
  expect_status 201 "restore version 1"
  request GET "/api/v1/dashboards/$id"
  expect_json '.dashboard.latest_version == 3 and .dashboard.title == "E2E dashboard"' "the restore is version 3 with version 1's title"
  request GET "/api/v1/dashboards/$id/versions"
  expect_json '[.versions[].version] | sort == [1, 2, 3]' "the dashboard lists its three versions"
  pass "restoring version 1 saves it again as version 3"

  for fixture in invalid-schema:schema failing-query:query_invalid unknown-ds:unknown_datasource \
    ch-insert:query_forbidden ch-multi:query_forbidden empty-query:query_empty nul:schema legacy:schema \
    broken-variables:variable_failed; do
    code="${fixture#*:}"
    fixture="${fixture%%:*}"
    request POST /api/v1/dashboards "@$FIXTURES/api/dashboard-$fixture.json"
    expect_error 422 invalid_spec "creating dashboard-$fixture.json"
    expect_json "[.issues[].code] | index(\"$code\") != null" "dashboard-$fixture.json is refused for $code"
  done
  pass "a Spec that breaks the schema, fails a query or writes through ClickHouse is refused with its issue"

  for fixture in evolved blank-summary all-variables; do
    create_dashboard "$FIXTURES/api/dashboard-$fixture.json"
  done
  pass "the evolved Spec shape, a blank summary and every variable type save"
}

numbers() {
  jq "[.frames[]?.fields[]? | select(.type == \"number\") | .values[] | select(. != null)]" "$TMP/body"
}

check_panel_data() {
  local proxy base
  as_key "$ADMIN_KEY"
  base="/api/v1/dashboards/$E2E_DASHBOARD/versions/1/panels"
  request GET "$base/rps/data"
  expect_status 200 "panel data of rps"
  [[ "$(numbers | jq 'map(select(. > 0)) | length')" -gt 0 ]] || fail "rps returns positive request rates: $(body_head)"
  pass "panel data runs a saved Prometheus query over the shop's span metrics"

  request GET "$base/log_services/data"
  expect_status 200 "panel data of log_services"
  expect_json '[.frames[0].fields[] | select(.name == "service") | .values[]] | index("frontend") != null' "log_services lists the frontend's log rows"
  pass "panel data runs a saved ClickHouse query over the shop's logs"

  request GET "$base/rps/data?query=up"
  expect_error 403 query_not_in_spec "panel data with query text"
  pass "panel data refuses query text that is not in the Spec"

  create_dashboard "$FIXTURES/api/proxy-dashboard.json"
  PROXY_DASHBOARD="$(field .dashboard.id)"
  proxy="/api/v1/dashboards/$PROXY_DASHBOARD/versions/1"
  request GET "$proxy/variables/job/values"
  expect_status 200 "values of the job variable"
  expect_json '.values | index("opentelemetry-demo/checkout") != null' "the job variable lists the shop's jobs"
  request GET "$proxy/panels/p_adhoc/data?var-pf=job%7C%3D%7Cfrontend-web"
  expect_status 200 "an adhoc filter on Prometheus"
  expect_json '[.frames[].labels.job] | unique == ["frontend-web"]' "the adhoc filter keeps one job"
  pass "variable values and adhoc filters run against Prometheus"

  request GET "$proxy/panels/p_series/data?var-n=50"
  expect_error 422 limit_exceeded "a panel over the series limit"
  request GET "$proxy/panels/p_points/data"
  expect_error 422 limit_exceeded "a panel over the point limit"
  request GET "$proxy/panels/p_sleep/data?var-delay=2" "" --max-time 30
  expect_error 504 query_timeout "a panel over the query timeout"
  pass "a datasource's series, point and timeout limits refuse a panel"

  request GET "$proxy/panels/p_up/data?var-nope=1"
  expect_error 400 invalid_request "a selection of an undeclared variable"
  pass "panel data refuses an undeclared variable"
}

mcp() {
  local auth=() method="$2" params="$3"
  if [[ -n "$1" ]]; then auth=(-H "Authorization: Bearer $1"); fi
  shift 3
  request POST /mcp "$(jq -nc --arg m "$method" --argjson p "$params" '{jsonrpc: "2.0", id: 1, method: $m, params: $p}')" \
    -H 'Accept: application/json, text/event-stream' -H 'MCP-Protocol-Version: 2025-11-25' ${auth[@]+"${auth[@]}"} "$@"
}

mcp_tool() {
  mcp "$1" tools/call "$(jq -nc --arg n "$2" --argjson a "$3" '{name: $n, arguments: $a}')"
  expect_status 200 "MCP $2"
  expect_json '.result.isError != true' "MCP $2 succeeds"
}

check_public_links() {
  local id link token first personal
  as_key "$ADMIN_KEY"
  id="$E2E_DASHBOARD"
  request POST "/api/v1/dashboards/$id/public-links" '{"variables":"frozen","label":"e2e"}'
  expect_status 201 "create a public link"
  token="$(field .token)"
  first="$token"
  link="$(field .link.id)"
  [[ "$token" == pub_* && "$(field .url)" == "$BASE_URL/p/$token" ]] || fail "a public link has a pub_ token and its /p/ address"
  pass "a key with Manage creates a public link and gets its address once"

  as_nobody
  request GET "/api/v1/public/$token"
  expect_status 200 "the public dashboard, signed out"
  [[ "$(header cache-control)" == no-store ]] || fail "a public read answers Cache-Control: no-store"
  expect_json '.dashboard_id == "'"$id"'" and ([.spec.panels[].queries[]? | has("query")] | any | not) and (.spec | has("tags") | not)' "a public dashboard holds no query text and no tags"
  request GET "/api/v1/public/$token/panels/rps/data"
  expect_status 200 "public panel data, signed out"
  [[ "$(numbers | jq length)" -gt 0 ]] || fail "public panel data returns the shop's request rate: $(body_head)"
  request GET "/api/v1/public/$token/panels/rps/data?query=up"
  expect_error 403 query_not_in_spec "public panel data with query text"
  pass "a public link shows the dashboard and its panel data signed out, without query text"

  mcp "$ADMIN_KEY" tools/call "$(jq -nc --arg d "$id" '{name: "create_public_link", arguments: {dashboard_id: $d, label: "mcp"}}')"
  expect_status 200 "MCP create_public_link"
  token="$(field '.result.structuredContent.url')"
  token="${token##*/p/}"
  [[ "$token" == pub_* ]] || fail "create_public_link returns the link's address: $(body_head)"
  mcp_tool "$ADMIN_KEY" list_public_links "$(jq -nc --arg d "$id" '{dashboard_id: $d}')"
  expect_json '[.result.structuredContent.public_links[].label] | sort == ["e2e", "mcp"]' "list_public_links lists both links"
  as_nobody
  request GET "/api/v1/public/$token"
  expect_status 200 "the link made over MCP, signed out"
  pass "the MCP tools create_public_link and list_public_links make and list working links"

  as_key "$ADMIN_KEY"
  request DELETE "/api/v1/dashboards/$id/public-links/$link"
  expect_status 204 "revoke a public link"
  as_nobody
  request GET "/api/v1/public/$first"
  expect_error 404 not_found "a revoked public link"
  request GET "/api/v1/public/$first/panels/rps/data"
  expect_error 404 not_found "panel data of a revoked public link"
  request GET "/api/v1/public/$token"
  expect_status 200 "the other link after the revoke"
  pass "revoking a public link leaves the others working"

  as_session "$ADMIN_JAR"
  request POST /api/v1/dashboards "@$FIXTURES/api/dashboard-valid.json"
  expect_status 201 "a person creates a dashboard in My Dashboards"
  personal="$(field .dashboard.id)"
  expect_json '.dashboard.folder.personal' "a person's default folder is My Dashboards"
  request POST "/api/v1/dashboards/$personal/public-links" '{"variables":"frozen"}'
  expect_error 409 personal_folder "a public link on My Dashboards"
  pass "a dashboard in My Dashboards cannot have a public link"
}

check_mcp() {
  as_nobody
  mcp "$ADMIN_KEY" initialize '{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"e2e","version":"1"}}'
  expect_status 200 "MCP initialize with a key"
  expect_json '.result.serverInfo.name == "slashobserve"' "MCP initialize names the server"
  mcp "$ADMIN_KEY" tools/list '{}'
  expect_status 200 "MCP tools/list"
  expect_json '[.result.tools[].name] as $t | ["create_dashboard", "update_panels", "start_run", "get_run", "create_public_link", "list_public_links"] | all(. as $n | $t | index($n) != null)' "tools/list offers the dashboard, run and public link tools"
  expect_json '[.result.tools[].name | select(startswith("delete_"))] | length == 0' "no MCP tool deletes anything"
  expect_json '.result.tools | map(select(.name == "list_public_links" or .name == "create_public_link") | {(.name): .annotations.readOnlyHint}) | add == {list_public_links: true, create_public_link: false}' "tools/list marks which tools only read"
  pass "/mcp lists the tools for a key, marks the read-only ones and offers none that deletes"

  mcp_tool "$ADMIN_KEY" get_dashboard "$(jq -nc --arg d "$E2E_DASHBOARD" '{dashboard_id: $d}')"
  expect_json '.result.content[0].text | contains("E2E dashboard")' "get_dashboard returns the dashboard"
  pass "an MCP tool call reads a dashboard with a key"

  mcp "$ADMIN_KEY" tools/list '{}' -H 'Origin: http://evil.example'
  expect_error 403 forbidden_origin "/mcp from another origin"
  mcp "" tools/list '{}' -b "$ADMIN_JAR"
  expect_status 401 "/mcp with only a session cookie"
  [[ "$(header www-authenticate)" == *resource_metadata=* ]] || fail "/mcp's 401 points at the protected resource metadata"
  pass "/mcp refuses another origin and a session cookie, and points clients at OAuth"
}

run_done() {
  request GET "/api/v1/observe/$1"
  LAST="$(field .request.state)"
  [[ "$LAST" == succeeded || "$LAST" == failed || "$LAST" == canceled ]]
}

wait_run() {
  poll "$RUN_TIMEOUT" "run $1 finishes" run_done "$1"
}

start_run() {
  request POST /api/v1/observe "$1"
  expect_status 202 "start a run with $1"
  RUN="$(field .request.id)"
}

expect_run() {
  wait_run "$RUN"
  expect_json ".request.state == \"$1\"" "$2 ends $1"
}

proposal_merges() {
  local proposal="$1" what="$2"
  request GET "/api/v1/proposals/$proposal"
  expect_status 200 "read the proposal of $what"
  request POST "/api/v1/proposals/$proposal/merge" "{\"revision\":$(field .revision)}"
  expect_status 200 "merge the proposal of $what"
  expect_json '.state == "merged"' "the proposal of $what is merged"
}

check_build_runs() {
  local dashboard finding proposal
  as_key "$ADMIN_KEY"
  start_run "$(jq -nc --arg p "$(jq -r .prompt "$FIXTURES/llm/observe-red-metrics.json")" '{prompt: $p}')"
  expect_run succeeded "the RED metrics build"
  expect_json '.request.result_kind == "version" and .request.result_version == 1' "the build saves version 1"
  expect_json '[.request.steps[] | select(.tool == "create_dashboard") | .status] == ["error", "ok"]' "the build's rejected save is a step before the one that passed"
  dashboard="$(field .request.dashboard_id)"
  request GET "/api/v1/dashboards/$dashboard"
  expect_json '[.version.spec.panels[].id] == ["req_rate", "req_status", "p99_latency"] and (.version.unverified.panels | length == 0)' "the build saved three verified panels"
  request GET "/api/v1/dashboards/$dashboard/versions/1/panels/req_rate/data"
  expect_status 200 "panel data of the built dashboard"
  [[ "$(numbers | jq length)" -gt 0 ]] || fail "the built dashboard's request rate has data: $(body_head)"
  pass "/observe builds a verified dashboard on the replay model, retrying a rejected save"

  start_run "$(jq -nc --arg p "$(jq -r .prompt "$FIXTURES/llm/observe-red-metrics-ask.json")" --arg d "$dashboard" '{prompt: $p, dashboard_id: $d}')"
  expect_run succeeded "the question about the RED dashboard"
  expect_json '.request.result_kind == "answer" and .request.finding.suggested_change == "add a requests by service panel" and .request.finding.observation_id == null' "the question ends in a finding that suggests a change"
  finding="$(field .request.finding.id)"
  request GET "/api/v1/dashboards/$dashboard"
  expect_json '.dashboard.latest_version == 1' "a question changes no dashboard"
  pass "a question about a dashboard ends in a private finding and changes nothing"

  start_run "$(jq -nc --arg f "$finding" --arg d "$dashboard" '{kind: "revise", applies_finding_id: $f, dashboard_id: $d}')"
  expect_run succeeded "the revision applying the finding"
  expect_json '.request.result_kind == "proposal" and .request.result_version == null' "a revision ends in a proposal"
  proposal="$(field .request.proposal_id)"
  request POST /api/v1/observe "$(jq -nc --arg f "$finding" --arg d "$dashboard" '{kind: "revise", applies_finding_id: $f, dashboard_id: $d}')"
  expect_status 200 "apply the same finding again"
  expect_json ".request.id == \"$RUN\"" "applying a finding twice answers the first request"
  request GET "/api/v1/dashboards/$dashboard"
  expect_json '.dashboard.latest_version == 1' "a proposal saves no version"
  proposal_merges "$proposal" "the revision"
  request GET "/api/v1/dashboards/$dashboard"
  expect_json '.dashboard.latest_version == 2 and ([.version.spec.panels[].id] | index("req_service") != null)' "the merge saves version 2 with the requests by service panel"
  pass "a finding's suggested change becomes a proposal, and merging it saves the next version"
  RED_DASHBOARD="$dashboard"

  start_run "$(jq -nc --arg p "$(jq -r .prompt "$FIXTURES/llm/observe-log-volume.json")" '{prompt: $p}')"
  expect_run succeeded "the log volume build"
  request GET "/api/v1/dashboards/$(field .request.dashboard_id)"
  expect_json '[.version.spec.panels[] | .id + ":" + .datasource] == ["log_volume:ch", "log_services:ch"]' "the log volume build saved two ClickHouse panels"
  pass "/observe builds a ClickHouse logs dashboard panel by panel"

  start_run "$(jq -nc --arg p "$(jq -r .prompt "$FIXTURES/llm/observe-slow-never-saves.json")" '{prompt: $p}')"
  expect_run failed "the build that never saves"
  expect_json '.request.failure_code == "no_tool_call" and .request.dashboard_id == null and (.request.allowed_actions | index("retry") != null)' "a build that never saves fails with no dashboard and offers a retry"
  pass "a build whose model never saves fails without a dashboard"
}

check_investigation() {
  local dashboard finding observation proposal prompt
  as_key "$ADMIN_KEY"
  create_dashboard "$FIXTURES/api/dashboard-valid.json"
  dashboard="$(field .dashboard.id)"
  prompt="$(jq -r .prompt "$FIXTURES/llm/ask-p99.json")"

  start_run "$(jq -nc --arg p "$prompt" --arg d "$dashboard" '{kind: "investigate", prompt: $p, dashboard_id: $d}')"
  request POST "/api/v1/observe/$RUN/cancel"
  [[ "$STATUS" == 200 || "$STATUS" == 202 ]] || fail "cancel a running investigation: got $STATUS: $(body_head)"
  wait_run "$RUN"
  expect_json '.request.state == "canceled" and .request.finding == null' "a canceled investigation saves no finding"
  pass "an investigation can be canceled before it answers"

  start_run "$(jq -nc --arg p "$prompt" --arg d "$dashboard" '{kind: "investigate", prompt: $p, dashboard_id: $d}')"
  expect_run succeeded "the investigation"
  expect_json '.request.kind == "investigate" and .request.investigation and .request.observation_id == null and .request.finding.title == "No p99 latency panel yet"' "a private investigation ends in its finding"
  finding="$(field .request.finding.id)"
  request POST "/api/v1/observe/$RUN/observation"
  expect_status 201 "save the investigation's answer"
  observation="$(field .observation_id)"
  request POST "/api/v1/observe/$RUN/observation"
  expect_status 200 "save the answer again"
  expect_json ".replayed and .observation_id == \"$observation\"" "saving an answer twice keeps one observation"
  request GET "/api/v1/observations/$observation"
  expect_status 200 "read the saved observation"
  pass "a private investigation's finding is saved once as an observation"

  start_run "$(jq -nc --arg f "$finding" --arg d "$dashboard" '{kind: "revise", applies_finding_id: $f, dashboard_id: $d}')"
  expect_run succeeded "the p99 panel revision"
  proposal="$(field .request.proposal_id)"
  request GET "/api/v1/proposals/$proposal"
  expect_json '.changes == [{"kind": "panel", "id": "p99_latency", "change": "added"}]' "the proposal adds the p99 panel"
  request POST "/api/v1/proposals/$proposal/discard" '{"reason":"e2e"}'
  expect_status 200 "discard the proposal"
  expect_json '.state == "discarded"' "the proposal is discarded"
  request GET "/api/v1/dashboards/$dashboard"
  expect_json '.dashboard.latest_version == 1' "a discarded proposal leaves the dashboard as it was"
  pass "an investigation's suggested change becomes a proposal that can be discarded"
}

check_comment_runs() {
  local dashboard thread finding proposal
  as_key "$ADMIN_KEY"
  create_dashboard "$FIXTURES/api/dashboard-valid.json"
  dashboard="$(field .dashboard.id)"
  request POST /api/v1/threads "$(jq -nc --arg d "dashboard:$dashboard" --arg b "@observe $(jq -r .prompt "$FIXTURES/llm/ask-per-route.json")" '{target: $d, version: 1, panel_id: "rps", body: $b}')"
  expect_status 201 "open a thread that asks @observe"
  thread="$(field .thread.id)"
  RUN="$(field .message.run.id)"
  [[ "$RUN" =~ ^[0-9a-f-]{36}$ ]] || fail "a message that asks @observe starts a run: $(body_head)"
  expect_run succeeded "the question in the thread"
  expect_json '.request.finding.suggested_change == "Show this per route"' "the answer in the thread suggests a change"
  finding="$(field .request.finding.id)"
  request POST "/api/v1/threads/$thread/apply" "{\"finding_id\":\"$finding\"}"
  [[ "$STATUS" == 200 || "$STATUS" == 201 || "$STATUS" == 202 ]] || fail "apply the answer in the thread: got $STATUS: $(body_head)"
  RUN="$(field .thread.revision.id)"
  expect_run succeeded "the revision from the thread"
  proposal="$(field .request.proposal_id)"
  proposal_merges "$proposal" "the thread's revision"
  request GET "/api/v1/dashboards/$dashboard"
  expect_json '.dashboard.latest_version == 2 and (.version.spec.panels[] | select(.id == "rps") | .title) == "Requests per second by route"' "the merge saves the panel per route"
  pass "a question in a comment thread is answered there, and its suggested change merges as a version"
}

check_import_repair() {
  local dashboard finding proposal
  as_key "$ADMIN_KEY"
  request POST /api/v1/imports "$(jq -nc --rawfile j "$FIXTURES/api/grafana-unverified.json" '{json: $j}')"
  expect_status 201 "import a Grafana dashboard with a failing panel"
  expect_json '[.version.unverified.panels[].panel_id] == ["p2"]' "the import keeps the failing panel as unverified"
  dashboard="$(field .dashboard.id)"
  pass "an import saves a failing panel as unverified"

  start_run "$(jq -nc --arg p "$(jq -r .prompt "$FIXTURES/llm/repair-after-import.json")" --arg d "$dashboard" '{prompt: $p, dashboard_id: $d}')"
  expect_run succeeded "the question about the unverified panel"
  finding="$(field .request.finding.id)"
  start_run "$(jq -nc --arg f "$finding" --arg d "$dashboard" '{kind: "revise", applies_finding_id: $f, dashboard_id: $d}')"
  expect_run succeeded "the repair of the unverified panel"
  proposal="$(field .request.proposal_id)"
  proposal_merges "$proposal" "the repair"
  request GET "/api/v1/dashboards/$dashboard"
  expect_json '.dashboard.latest_version == 2 and (.version.unverified.panels | length == 0) and (.version.spec.panels[1].queries[0].query == "sum(traces_span_metrics_calls_total)")' "the repair verifies every panel"
  pass "the agent repairs an imported panel that failed, through a merged proposal"
}

suggestion_done() {
  request GET "/api/v1/dashboards/$1/suggestions/$2"
  LAST="$(field .suggestion.state)"
  [[ "$LAST" == succeeded || "$LAST" == failed ]]
}

suggest() {
  local dashboard="$1" fixture="$2" suggestion
  request POST "/api/v1/dashboards/$dashboard/suggestions" "$(jq -nc --arg p "$(jq -r .prompt "$FIXTURES/llm/$fixture.json")" '{version: 1, panel_id: "rps", prompt: $p}')"
  expect_status 202 "ask for a suggestion with $fixture"
  suggestion="$(field .suggestion.id)"
  poll "$RUN_TIMEOUT" "suggestion $fixture finishes" suggestion_done "$dashboard" "$suggestion"
  expect_json '.suggestion.state == "succeeded"' "suggestion $fixture succeeds"
}

check_suggestions() {
  local dashboard
  as_key "$ADMIN_KEY"
  create_dashboard "$FIXTURES/api/dashboard-valid.json"
  dashboard="$(field .dashboard.id)"
  suggest "$dashboard" suggest-p95
  expect_json '[.suggestion.panel.queries[].legend] == [null, "p95"]' "the suggestion adds a p95 query to the panel"
  suggest "$dashboard" suggest-repair
  expect_json '.suggestion.usage.repair_rounds == 1 and (.suggestion.panel.queries[0].query | endswith("[5m]))"))' "the suggestion repairs its broken query before it succeeds"
  request GET "/api/v1/dashboards/$dashboard"
  expect_json '.dashboard.latest_version == 1' "a suggestion saves nothing"
  pass "a panel suggestion proposes one validated panel, repairs a broken query and saves nothing"
}

check_activity() {
  as_key "$ADMIN_KEY"
  request GET "/api/v1/activity?dashboard_id=$RED_DASHBOARD&limit=100"
  expect_status 200 "the RED dashboard's activity"
  expect_json '[.activity[].type] as $t | ["dashboard.created", "run.succeeded", "proposal.opened", "proposal.merged", "dashboard.version_created"] | all(. as $n | $t | index($n) != null)' "the activity log has the build, the proposal and the merge"
  pass "the activity log records the build, its proposal and the merge"
}

check_webhooks() {
  local webhook domain="hooks-$RUN_ID.invalid" create
  create="{\"name\":\"e2e\",\"url\":\"https://$domain/e2e\",\"event_types\":[\"dashboard.created\"]}"
  as_key "$EDITOR_KEY"
  request GET /api/v1/webhooks
  expect_error 403 forbidden_role "an Editor key reading webhooks"
  as_key "$ADMIN_KEY"
  request POST /api/v1/webhooks "$create"
  expect_error 403 outbound_domain_not_allowed "a webhook to a domain off the allowlist"
  pass "only an Admin manages webhooks, and only to an allowed domain"

  as_session "$ADMIN_JAR"
  request POST /api/v1/outbound-domains "{\"domain\":\"$domain\"}"
  expect_status 201 "an Admin allows $domain"
  as_key "$ADMIN_KEY"
  request POST /api/v1/webhooks "$create"
  expect_status 201 "an Admin key adds a webhook"
  webhook="$(field .webhook.id)"
  [[ "$webhook" =~ ^[0-9a-f-]{36}$ ]] || fail "a new webhook has an id: $(body_head)"
  request POST "/api/v1/webhooks/$webhook/test" "" --max-time 30
  expect_status 200 "send a test event"
  expect_json '.delivery.outcome == "failed" and .delivery.error_code == "unreachable"' "a test to an unreachable receiver records a failed attempt"
  request GET "/api/v1/webhooks/$webhook/deliveries"
  expect_status 200 "the webhook's deliveries"
  expect_json '[.deliveries[].event_type] == ["webhook.test"]' "the failed test is in the delivery history"
  request DELETE "/api/v1/webhooks/$webhook"
  expect_status 204 "delete the webhook"
  as_session "$ADMIN_JAR"
  request DELETE "/api/v1/outbound-domains/$domain"
  expect_status 204 "stop allowing $domain"
  pass "a webhook's test to an unreachable receiver is recorded as a failed delivery"
}

payment_errors_seen() {
  place_order >/dev/null
  prom_positive 'sum(increase(traces_span_metrics_calls_total{service_name="payment",status_code="STATUS_CODE_ERROR"}[2m]))' || return 1
  explore_has ch "SELECT count() AS n FROM otel_traces WHERE ServiceName = 'payment' AND StatusCode = 'Error' AND \$__timeFilter(Timestamp)" instant now-2m \
    '.frames[0].fields[0].values[0] > 0'
}

charge_succeeded_since() {
  place_order >/dev/null
  explore_has ch "SELECT count() AS n FROM otel_traces WHERE ServiceName = 'payment' AND SpanName = 'oteldemo.PaymentService/Charge' AND StatusCode != 'Error' AND \$__timeFilter(Timestamp)" instant "$1" \
    '.frames[0].fields[0].values[0] > 0'
}

reset_fault() {
  if ((FAULT_SET == 1)); then
    "$ASTRONOMY" flag "$FAULT_FLAG" off >/dev/null 2>&1 || true
    FAULT_SET=0
  fi
}

check_fault() {
  local reset_at
  as_key "$ADMIN_KEY"
  FAULT_SET=1
  "$ASTRONOMY" flag "$FAULT_FLAG" 100% >/dev/null || fail "set $FAULT_FLAG"
  poll 300 "failed charges reach Prometheus and ClickHouse" payment_errors_seen
  pass "$FAULT_FLAG makes charges fail, seen in Prometheus and in ClickHouse through the server"
  reset_fault
  reset_at="$(($(date +%s) * 1000))"
  poll 180 "a charge succeeds after the reset" charge_succeeded_since "$reset_at"
  pass "resetting $FAULT_FLAG lets charges succeed again"
}

four_minutes_of_history() {
  prom_at_least 'min(count_over_time(traces_span_metrics_calls_total{service_name="frontend",span_kind="SPAN_KIND_SERVER"}[5m]))' 5
}

check_history() {
  as_key "$ADMIN_KEY"
  poll 300 "Prometheus holds four minutes of the frontend's span metrics" four_minutes_of_history
  request GET "/api/v1/dashboards/$PROXY_DASHBOARD/versions/1/panels/p_up/data?from=now-4m&to=now"
  expect_status 200 "four minutes of panel data"
  [[ "$(numbers | jq 'map(select(. > 0)) | length')" -ge 4 ]] || fail "four minutes of p_up hold a value at every step: $(body_head)"
  pass "a panel over four minutes of history has a value at every step"
}

api_checks() {
  RUN_ID="$(date +%s)"
  check_sign_in
  check_datasources
  check_dashboards
  check_panel_data
  check_public_links
  check_mcp
  check_build_runs
  check_investigation
  check_comment_runs
  check_import_repair
  check_suggestions
  check_activity
  check_webhooks
  check_fault
  check_history
}

TMP=""
LOCK_FILE="/tmp/${PROJECT}-run.lock"
WARM_MARKER="/tmp/${PROJECT}-warm"
WARM_MAX_AGE=1800
WARM_WAIT=600
ORPHANED_LOCK_WAIT=60

lock_owner() {
  local owner="" tries=10
  while ((tries-- > 0)); do
    owner="$(tr -cd '0-9' <"$LOCK_FILE" 2>/dev/null || true)"
    [[ -z "$owner" ]] || break
    sleep 0.2
  done
  if [[ -z "$owner" ]]; then
    printf 'pid unknown'
  elif kill -0 "$owner" 2>/dev/null || [[ -n "$(ps -p "$owner" -o pid= 2>/dev/null)" ]]; then
    printf 'pid %s' "$owner"
  else
    printf 'pid %s exited; a leftover child still holds the lock, retry shortly' "$owner"
  fi
}

lock_owner_exited() {
  local owner
  owner="$(tr -cd '0-9' <"$LOCK_FILE" 2>/dev/null || true)"
  [[ -n "$owner" ]] && ! kill -0 "$owner" 2>/dev/null
}

read -r -d '' LOCK_PERL <<'PERL' || true
use Fcntl qw(:flock);
my ($path, $pid) = @ARGV;
open(my $f, ">&=", 9) or exit 2;
flock($f, LOCK_EX | LOCK_NB) or exit($!{EWOULDBLOCK} ? 1 : 2);
my @held = stat($f);
my @named = lstat($path);
exit 3 unless @named && !-l _ && $held[0] == $named[0] && $held[1] == $named[1];
truncate($f, 0) or exit 2;
syswrite($f, "$pid\n") or exit 2;
chmod(0666, $f);
PERL

acquire_lock() {
  local rc=0 waited=0 orphaned=0
  [[ ! -L "$LOCK_FILE" ]] || fail "$LOCK_FILE is a symlink; remove it"
  [[ ! -d "$LOCK_FILE" ]] || fail "stale directory from an older e2e.sh at $LOCK_FILE; rmdir it"
  { exec 9>>"$LOCK_FILE"; } 2>/dev/null || fail "cannot open $LOCK_FILE"
  while :; do
    rc=0
    perl -e "$LOCK_PERL" "$LOCK_FILE" "$$" || rc=$?
    [[ "$rc" == 1 && "${1:-}" == wait_for_warm ]] || break
    if warm_pending; then
      ((waited++ < WARM_WAIT)) || break
    else
      { lock_owner_exited || warm_ready; } && ((orphaned++ < ORPHANED_LOCK_WAIT)) || break
    fi
    sleep 1
  done
  case "$rc" in
    0) ;;
    1) fail "another e2e run is active ($(lock_owner))" ;;
    3) fail "$LOCK_FILE was replaced while locking it; retry" ;;
    *) fail "flock failed (exit $rc)" ;;
  esac
}

cleanup() {
  trap '' INT TERM HUP
  reset_fault
  if [[ -n "$CHILD_PID" ]]; then
    kill "$CHILD_PID" 2>/dev/null || true
    wait "$CHILD_PID" 2>/dev/null || true
  fi
  if [[ -n "$TMP" ]]; then rm -rf "$TMP"; fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

data_ready() { shop_metrics_present && logs_and_traces_present; }

ensure_stack() {
  if stack_reusable; then
    if poll_try 30 2 data_ready; then
      echo "Reusing the healthy $PROJECT stack at $BASE_URL"
      return 0
    fi
    echo "Stack $PROJECT not serving data within 30s (last: $LAST); rebooting"
  fi
  boot
}

browser() {
  ensure_stack
  cd "$ROOT/web"
  grouped bun run e2e:install
  grouped env SLASHOBSERVE_E2E_BASE_URL="$BASE_URL" bun run e2e
}

case "${1:-run}" in
  run | warm | up | browser | down | logs)
    case "${1:-run}" in
      logs) ;;
      warm | down) acquire_lock ;;
      *) acquire_lock wait_for_warm ;;
    esac
    TMP="$(mktemp -d)"
    OUT_FILE="$TMP/capture.out"
    ERR_FILE="$TMP/capture.err"
    ;;
esac

case "${1:-run}" in
  run)
    boot
    api_checks
    ;;
  warm) warm ;;
  up) ensure_stack ;;
  browser) browser ;;
  down)
    rm -f "$WARM_MARKER"
    grouped "$ASTRONOMY" down --volumes
    ;;
  logs) all_logs ;;
  -h | --help | help) usage ;;
  *)
    usage >&2
    exit 2
    ;;
esac
