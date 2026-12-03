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
  run      reset the isolated ${PROJECT} compose stack and boot it (default);
           the stack is left running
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
