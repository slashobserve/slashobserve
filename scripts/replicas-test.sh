#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

BIN="$TMP/bin"
LOG="$TMP/calls.log"
RT="$TMP/runtime"
mkdir -p "$BIN"

cat >"$BIN/docker" <<'EOF'
#!/usr/bin/env bash
printf 'docker %s\n' "$*" >>"$CALLS_LOG"
[[ -z "${SLASHOBSERVE_REPLICAS_AGENT_WORKERS:-}" ]] || printf 'workers=%s\n' "$SLASHOBSERVE_REPLICAS_AGENT_WORKERS" >>"$CALLS_LOG"
case "$1" in
  compose)
    case " $* " in
      *" version --short "*) printf '%s\n' "${FAKE_COMPOSE_VERSION:-2.29.1}" ;;
      *" logs "*) printf 'server-1 | DATABASE_URL=postgres://slashobserve:hunter2@pgbouncer/db\nserver-2 | ready\n' ;;
      *" exec "*) [[ -z "${FAKE_PSQL:-}" ]] || printf '%s\n' "$FAKE_PSQL" ;;
      *" up "*) exit "${FAKE_UP_EXIT:-0}" ;;
    esac
    ;;
  logs)
    if [[ "$2" == --tail ]]; then
      printf 'log of %s Authorization: Bearer sok_abc\n' "$4"
    else
      printf '%s\n' "${FAKE_SERVER_LOG:-}"
    fi
    ;;
  ps) printf '%s' "${FAKE_PS:-}" ;;
  inspect)
    var="FAKE_INSPECT_${!#//[^a-zA-Z0-9]/_}"
    [[ -n "${!var+x}" ]] || exit 1
    printf '%s\n' "${!var}"
    ;;
esac
EOF

cat >"$BIN/curl" <<'EOF'
#!/usr/bin/env bash
url="${!#}"
printf 'curl %s\n' "$url" >>"$CALLS_LOG"
port="$(sed -E 's#^https?://[^:/]+:([0-9]+).*#\1#' <<<"$url")"
case "$url" in
  */readyz) [[ " ${FAKE_NOT_READY:-} " != *" $port "* ]] || exit 7 ;;
  */metrics) cat "$FAKE_METRICS" ;;
  */api/v1/query) printf '%s' "${FAKE_PROM:-}" ;;
  *) exit 22 ;;
esac
EOF
chmod +x "$BIN/docker" "$BIN/curl"

passed=0
failed=0

expect() {
  local name="$1" want_code="$2" want="$3" code=0 got
  shift 3
  : >"$LOG"
  got="$("$@" 2>&1)" || code=$?
  calls="$(cat "$LOG")"
  if [[ "$code" == "$want_code" && "$got" == "$want" ]]; then
    passed=$((passed + 1))
  else
    failed=$((failed + 1))
    printf 'FAIL %s\n  want (%s): %s\n  got  (%s): %s\n' "$name" "$want_code" "$want" "$code" "$got"
  fi
}

expect_calls() {
  local name="$1" want="$2"
  if [[ "$calls" == "$want" ]]; then
    passed=$((passed + 1))
  else
    failed=$((failed + 1))
    printf 'FAIL %s\n  want: %s\n  got:  %s\n' "$name" "${want//$'\n'/ | }" "${calls//$'\n'/ | }"
  fi
}

clean_env() {
  env -u SLASHOBSERVE_REPLICAS_PORT -u SLASHOBSERVE_REPLICAS_ONE_PORT -u SLASHOBSERVE_REPLICAS_TWO_PORT \
    -u SLASHOBSERVE_REPLICAS_DEX_PORT -u SLASHOBSERVE_REPLICAS_PROMETHEUS_PORT -u REPLICAS_POLL_SECONDS \
    LC_ALL=C PATH="$BIN:$PATH" CALLS_LOG="$LOG" "$@"
}

replicas() {
  clean_env bash "$ROOT/scripts/replicas.sh" "$@"
}

cat >"$TMP/sourced" <<'EOF'
#!/usr/bin/env bash
. "$ROOT/scripts/replicas.sh"
RUNTIME="$RT"
ADMIN_KEY_FILE="$RT/admin.key"
EDITOR_KEYS_FILE="$RT/editor.keys"
LOAD_REPORTS="$RT/reports"
sleep() { printf 'sleep %s\n' "$*" >>"$CALLS_LOG"; }
eval "$1"
EOF
chmod +x "$TMP/sourced"
export ROOT RT

sourced() {
  clean_env "$TMP/sourced" "$1"
}

usage_first_line='Usage: scripts/replicas.sh <command>'
for args in "" help -h --help; do
  code=0
  out="$(replicas $args 2>&1)" || code=$?
  if [[ "$code" == 0 && "$out" == "$usage_first_line"* && "$out" == *"remove the slashobserve-replicas containers and volumes and /tmp/slashobserve-replicas; nothing else"* ]]; then
    passed=$((passed + 1))
  else
    failed=$((failed + 1))
    printf "FAIL '%s' prints the usage (exit %s)\n" "$args" "$code"
  fi
done
code=0
out="$(replicas nonsense 2>/dev/null)" || code=$?
if [[ "$code" == 2 && -z "$out" ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL an unknown command prints the usage to stderr and exits 2 (exit %s)\n' "$code"; fi

for cmd in stop kill start; do
  for n in 0 3 x ''; do
    expect "$cmd refuses the server '$n'" 1 "replicas: the server is 1 or 2, not '$n'" replicas "$cmd" "$n"
  done
done
expect "stop stops one server gracefully" 0 'replicas: server 1 stopped' replicas stop 1
expect_calls "stop stops one server gracefully" 'docker stop -t 30 slashobserve-replicas-server-1'
expect "kill kills one server" 0 'replicas: server 2 killed' replicas kill 2
expect_calls "kill kills one server" 'docker kill slashobserve-replicas-server-2'
expect "start starts a server and waits until it is ready" 0 'replicas: server 2 ready' replicas start 2
expect_calls "start starts a server and waits until it is ready" 'docker start slashobserve-replicas-server-2
curl http://localhost:48082/readyz'
expect "the server ports can be overridden" 0 'replicas: server 1 ready' clean_env SLASHOBSERVE_REPLICAS_ONE_PORT=5001 \
  bash "$ROOT/scripts/replicas.sh" start 1
expect_calls "the server ports can be overridden" 'docker start slashobserve-replicas-server-1
curl http://localhost:5001/readyz'

expect "status lists the project's containers" 0 '' replicas status
if [[ "$calls" == "docker compose -f $ROOT/deploy/compose/compose.yaml -f $ROOT/deploy/compose/compose.build.yaml -f $ROOT/deploy/compose/compose.replicas.yaml -p slashobserve-replicas ps --format table {{.Name}}\t{{.Status}}" ]]; then
  passed=$((passed + 1))
else
  failed=$((failed + 1))
  printf 'FAIL status runs compose on the replicas files and project only\n  got: %s\n' "$calls"
fi
expect "logs are redacted" 0 $'server-1 | DATABASE_URL=postgres://[redacted]@pgbouncer/db\nserver-2 | ready' replicas logs
if [[ "$calls" == *" logs --no-color --tail 200 server haproxy pgbouncer" ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL logs reads 200 lines by default\n  got: %s\n' "$calls"; fi
replicas logs 15 >/dev/null
if [[ "$(cat "$LOG")" == *" logs --no-color --tail 15 server haproxy pgbouncer" ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL logs reads the given number of lines\n'; fi

for n in 0 65 abc 1.5 ''; do
  expect "workers refuses '$n'" 1 'replicas: workers is a whole number from 1 to 64' replicas workers "$n"
done
expect "workers needs a recent docker compose" 1 \
  "replicas: docker compose 2.20.0 is older than 2.24.4, which the stack's !reset and !override need" clean_env FAKE_COMPOSE_VERSION=2.20.0 bash "$ROOT/scripts/replicas.sh" workers 8
expect "workers needs running servers" 1 'replicas: no server containers in slashobserve-replicas; run up first' replicas workers 8
expect "workers recreates the servers and checks they log the new count" 0 'replicas: servers run with 8 agent workers' \
  clean_env FAKE_PS=$'a\nb\n' FAKE_SERVER_LOG='{"msg":"agent workers configured","workers":8}' \
  bash "$ROOT/scripts/replicas.sh" workers 8
if [[ "$calls" == *$'up -d --no-deps --force-recreate --scale server=2 --wait server\nworkers=8\n'* && "$calls" == *'curl http://localhost:48082/readyz'* ]]; then
  passed=$((passed + 1))
else
  failed=$((failed + 1))
  printf 'FAIL workers passes the count to compose and waits for each server\n  got: %s\n' "${calls//$'\n'/ | }"
fi
expect "workers fails when a server did not pick up the count" 1 'replicas: server 1 did not log agent workers configured with workers 8' \
  clean_env FAKE_PS=$'a\nb\n' FAKE_SERVER_LOG='{"msg":"agent workers configured","workers":4}' \
  bash "$ROOT/scripts/replicas.sh" workers 8

expect "die redacts its message" 1 'replicas: cannot reach postgres://[redacted]@db' sourced 'die "cannot reach postgres://u:pw@db"'
expect "a failed item prints its line and both servers' logs, redacted" 1 'FAIL  C7 token=[redacted] leaked
--- last 200 log lines of server 1
log of slashobserve-replicas-server-1 Authorization: [redacted]
--- last 200 log lines of server 2
log of slashobserve-replicas-server-2 Authorization: [redacted]' sourced 'ITEM=C7; fail "token=abc leaked"'

expect "wait_ready gives up after the given seconds" 1 'replicas: http://localhost:48081/readyz did not answer 200 within 3s' \
  clean_env FAKE_NOT_READY=48081 "$TMP/sourced" 'wait_ready "$ONE" 3'
if [[ "$(grep -c readyz <<<"$calls")/$(grep -c '^sleep 1$' <<<"$calls")" == 3/3 ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL wait_ready polls once a second\n  got: %s\n' "${calls//$'\n'/ | }"; fi

expect "wait_prometheus_series returns once the query has a result" 0 '' \
  clean_env FAKE_PROM='{"status":"success","data":{"result":[{"value":[1,"2"]}]}}' "$TMP/sourced" 'wait_prometheus_series up 10'
if [[ "$calls" == 'curl http://localhost:49090/api/v1/query' ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL wait_prometheus_series asks Prometheus once\n  got: %s\n' "$calls"; fi
expect "wait_prometheus_series fails on an empty result" 1 'replicas: Prometheus returned no value for up within 6s' \
  clean_env FAKE_PROM='{"status":"success","data":{"result":[]}}' REPLICAS_POLL_SECONDS=3 "$TMP/sourced" 'wait_prometheus_series up 6'
if [[ "$(grep -c '^sleep 3$' <<<"$calls")" == 2 ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL wait_prometheus_series polls every REPLICAS_POLL_SECONDS\n  got: %s\n' "${calls//$'\n'/ | }"; fi

expect "eventually returns once the condition holds" 0 '' sourced 'n=0; third() { n=$((n + 1)); ((n >= 3)); }; eventually 5 "x" third'
if [[ "$(grep -c '^sleep 1$' <<<"$calls")" == 2 ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL eventually sleeps between tries only\n'; fi
expect "eventually fails the item when the condition never holds" 1 $'FAIL  C3 the fleet did not hold within 2s\n--- last 200 log lines of server 1\n--- last 200 log lines of server 2' sourced 'ITEM=C3; docker() { :; }; eventually 2 "the fleet" false'

expect "boot_key creates a world-readable key under a private runtime" 0 '700 755 644' sourced 'boot_key; { stat -c %a "$RUNTIME" "$RUNTIME/boot" "$RUNTIME/boot/boot.key" 2>/dev/null || stat -f %Lp "$RUNTIME" "$RUNTIME/boot" "$RUNTIME/boot/boot.key"; } | tr "\n" " " | sed "s/ $//"'
first_key="$(cat "$RT/boot/boot.key")"
if [[ "$first_key" =~ ^sok_[A-Za-z0-9_-]{43}$ ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL the boot key is a URL-safe sok_ key\n'; fi
sourced 'boot_key' >/dev/null
if [[ "$(cat "$RT/boot/boot.key")" == "$first_key" ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL boot_key keeps an existing key\n'; fi

printf 'sok_v\n' >"$RT/viewer.keys"
printf 'sok_e0\nsok_e1\nsok_e2\n' >"$RT/editor.keys"
printf 'sok_admin\n' >"$RT/admin.key"
expect "keys keeps existing keys" 0 "replicas: keys exist in $RT" sourced keys
expect "editor_key reads the nth editor key from zero" 0 'sok_e2' sourced 'editor_key 2'
expect "admin_key reads the admin key" 0 'sok_admin' sourced admin_key

expect "the compose stack fails up with the logs" 1 $'server-1 | DATABASE_URL=postgres://[redacted]@pgbouncer/db\nserver-2 | ready\nreplicas: the stack did not become healthy' \
  clean_env FAKE_UP_EXIT=1 "$TMP/sourced" up

expect "check needs both servers ready" 1 'replicas: server 2 is not ready at http://localhost:48082; run scripts/replicas.sh up' \
  clean_env FAKE_NOT_READY=48082 "$TMP/sourced" check
expect "check names the known items for an unknown one" 1 'replicas: unknown item C99; the items are C1 C2 C3 C4 C5 C6 C7 C8 C15 C12 C13 C14 C9 C10 C11' sourced 'check C1 C99'
expect "check runs a named item" 0 'PASS  C1 migrations ran once; both servers are ready and neither restarted' \
  clean_env FAKE_INSPECT_slashobserve_replicas_server_1='0 false' FAKE_INSPECT_slashobserve_replicas_server_2='0 false' \
  "$TMP/sourced" 'check C1'
expect "a restarted server fails the item" 1 'FAIL  C1 server 2 restarted or was OOM killed (1 false)
--- last 200 log lines of server 1
log of slashobserve-replicas-server-1 Authorization: [redacted]
--- last 200 log lines of server 2
log of slashobserve-replicas-server-2 Authorization: [redacted]' \
  clean_env FAKE_INSPECT_slashobserve_replicas_server_1='0 false' FAKE_INSPECT_slashobserve_replicas_server_2='1 false' \
  "$TMP/sourced" 'check C1'

rm -f "$RT/admin.key"
expect "check needs the keys" 1 "replicas: no keys in $RT; run scripts/replicas.sh keys" sourced check
printf 'sok_admin\n' >"$RT/admin.key"

cat >"$TMP/metrics" <<'EOF'
# HELP slashobserve_fleet_servers Servers.
slashobserve_fleet_servers 2
slashobserve_fleet_servers_total 9
slashobserve_datasource_slots_limit{datasource="prom_small"} 4
slashobserve_jobs_total{kind="a"} 3
slashobserve_jobs_total{kind="b"} 4.5
EOF
expect "metric reads the first exact series" 0 '2' clean_env FAKE_METRICS="$TMP/metrics" "$TMP/sourced" 'metric 1 slashobserve_fleet_servers'
expect "metric_is compares numbers" 0 '' clean_env FAKE_METRICS="$TMP/metrics" "$TMP/sourced" 'metric_is 2 slashobserve_fleet_servers 2.0 && ! metric_is 2 slashobserve_fleet_servers 1 && ! metric_is 2 slashobserve_missing 0 && fleet_is 2 && slots_are 4'
expect "metric_sum adds every series with a prefix" 0 '7.5' clean_env FAKE_METRICS="$TMP/metrics" "$TMP/sourced" 'metric_sum 1 slashobserve_jobs_total{'

printf '{"dashboard":{"id":"d1","panels":[{"title":"a"},{"title":null}]}}' >"$TMP/body.json"
expect "json_field walks objects and lists and prints null as empty" 0 $'d1\na\n[]' sourced "json_field '$TMP/body.json' dashboard.id; json_field '$TMP/body.json' dashboard.panels.0.title; printf '[%s]' \"\$(json_field '$TMP/body.json' dashboard.panels.1.title)\""
expect "sql_list quotes each id" 0 "'a','b'" sourced 'sql_list a b'
expect "sql_list of nothing is empty" 0 '' sourced 'sql_list'
expect "the check spec is valid JSON with the given title" 0 'Replicas check rps' sourced 'check_spec "Replicas check" | python3 -c "import json, sys; d = json.load(sys.stdin); print(d[\"title\"], d[\"panels\"][0][\"id\"])"'
expect "form_field reads one query parameter" 0 'a b' sourced 'form_field "http://x/cb?code=c1&state=a+b" state'
expect "pkce_challenge follows RFC 7636" 0 'E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM' sourced 'pkce_challenge dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk'
printf 'event: ready\n\nid: 1\nevent: x\n\nid: 22\ndata: {}\n' >"$TMP/stream"
expect "sse_ids and sse_last_id read the event ids" 0 $'1\n22\n22' sourced "sse_ids '$TMP/stream'; sse_last_id '$TMP/stream'"
expect "sse_last_id of a stream without ids is empty" 0 '' sourced "sse_last_id /dev/null"

cat >"$TMP/stats.csv" <<'EOF'
10:00:00,slashobserve-replicas-server-1,12.00%,300MiB / 2GiB
10:00:05,slashobserve-replicas-server-1,40.20%,1.5GiB / 2GiB
10:00:00,slashobserve-replicas-pgbouncer,1.00%,2048KiB / 1GiB
10:00:05,slashobserve-replicas-pgbouncer,0.50%,1048576B / 1GiB
EOF
expect "resource_peaks reports each container's peak CPU and memory in MiB" 0 \
  $'| slashobserve-replicas-pgbouncer | 1% | 2 MiB |\n| slashobserve-replicas-server-1 | 40% | 1536 MiB |' sourced "resource_peaks '$TMP/stats.csv'"

cat >"$TMP/pg.txt" <<'EOF'
10:00:00|active|3
10:00:00|idle|5
10:00:00||2
10:00:05|active|7
10:00:05|idle|1
EOF
expect "pg_peaks reports the peak per state and of all states at one time" 0 \
  $'| active | 7 |\n| all states together | 10 |\n| background | 2 |\n| idle | 5 |' sourced "pg_peaks '$TMP/pg.txt'"

printf 'database|user|cl_active|cl_waiting|sv_active|sv_idle|sv_used|sv_tested|sv_login|maxwait|pool_mode\n' >"$TMP/pools.header"
cat >"$TMP/pools.txt" <<'EOF'
10:00:00|slashobserve|slashobserve|4|1|3|2|0|0|0|0|transaction
10:00:05|slashobserve|slashobserve|9|0|5|1|1|0|0|2|transaction
10:00:05|pgbouncer|pgbouncer|99|99|99|99|99|0|0|99|statement
EOF
expect "pool_peaks reports the slashobserve pool only, by column name" 0 \
  $'| cl_active | 9 |\n| cl_waiting | 1 |\n| sv_active | 5 |\n| sv_idle | 2 |\n| sv_used | 1 |\n| maxwait | 2 |' sourced "pool_peaks '$TMP/pools.txt' '$TMP/pools.header'"

expect "restarted_containers names only restarted or OOM-killed containers" 0 ' slashobserve-replicas-server-2 restarts=2 oom=false slashobserve-replicas-postgres-1 restarts=0 oom=true' \
  clean_env FAKE_PS=$'a\nb\nc\n' FAKE_INSPECT_a='/slashobserve-replicas-server-1 restarts=0 oom=false' \
  FAKE_INSPECT_b='/slashobserve-replicas-server-2 restarts=2 oom=false' FAKE_INSPECT_c='/slashobserve-replicas-postgres-1 restarts=0 oom=true' \
  "$TMP/sourced" restarted_containers
expect "running_servers lists the servers that run" 0 ' 2' clean_env FAKE_INSPECT_slashobserve_replicas_server_1=false FAKE_INSPECT_slashobserve_replicas_server_2=true \
  "$TMP/sourced" running_servers

mkdir -p "$TMP/report" "$TMP/samples"
printf '# Load test\n' >"$TMP/report/report.md"
cp "$TMP/stats.csv" "$TMP/samples/docker-stats.csv"
cp "$TMP/pg.txt" "$TMP/samples/pg-activity.txt"
cp "$TMP/pools.txt" "$TMP/samples/pgbouncer-pools.txt"
cp "$TMP/pools.header" "$TMP/samples/pgbouncer-pools.header"
expect "finish_load writes the samples and peaks into the report" 0 '' \
  clean_env FAKE_PSQL='1.50|3|5|SELECT 1 WHERE password=hunter2' "$TMP/sourced" "finish_load '$TMP/report' '$TMP/samples' ' server-2 restarts=1'"
want_report='# Load test
| no container restarted or was OOM killed | FAIL |  server-2 restarts=1 |

## Resource use

Peak over the run, sampled every 5 s.

| Container | Peak CPU | Peak memory |
| --- | --- | --- |
| slashobserve-replicas-pgbouncer | 1% | 2 MiB |
| slashobserve-replicas-server-1 | 40% | 1536 MiB |

## Postgres connections

| State | Peak |
| --- | --- |
| active | 7 |
| all states together | 10 |
| background | 2 |
| idle | 5 |

## PgBouncer pool slashobserve

| Column | Peak |
| --- | --- |
| cl_active | 9 |
| cl_waiting | 1 |
| sv_active | 5 |
| sv_idle | 2 |
| sv_used | 1 |
| maxwait | 2 |

The ten slowest statements by mean time are in slow-queries.txt.'
if [[ "$(cat "$TMP/report/report.md")" == "$want_report" ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL finish_load appends the gate and the peaks to report.md\n  got: %s\n' "$(cat "$TMP/report/report.md")"; fi
if [[ "$(cat "$TMP/report/slow-queries.txt")" == '1.50|3|5|SELECT 1 WHERE password=[redacted]' && "$(cat "$TMP/report/containers.txt")" == ' server-2 restarts=1' && -f "$TMP/report/docker-stats.csv" && -z "$(ls "$TMP/samples")" ]]; then
  passed=$((passed + 1))
else
  failed=$((failed + 1))
  printf 'FAIL finish_load moves the samples and writes redacted slow queries and the containers\n'
fi

expect "load refuses an unknown option" 1 'replicas: unknown option --fast' sourced 'load --fast x'
expect "load needs a value for --only" 1 'replicas: --only needs viewers, streams, mcp or agent' sourced 'load --only'
expect "load refuses an unknown part" 1 'replicas: --only is viewers, streams, mcp or agent' sourced 'load --only everything x'
expect "load needs a label" 1 'replicas: give the run a label of lowercase letters, digits and dashes, for example servers2-workers8' sourced 'load --only mcp'
expect "load refuses a label with other characters" 1 'replicas: give the run a label of lowercase letters, digits and dashes, for example servers2-workers8' sourced 'load Servers_2'
rm -f "$RT/viewer.keys"
expect "load needs the keys" 1 "replicas: no keys in $RT; run scripts/replicas.sh keys" sourced 'load run-1'
printf 'sok_v\n' >"$RT/viewer.keys"
expect "load needs a running server" 1 'replicas: no server of slashobserve-replicas is running; run scripts/replicas.sh up' sourced 'load run-1'

expect "down removes only the project and its runtime directory" 0 'replicas: deleting project slashobserve-replicas only' sourced down
if [[ "$calls" == *"-p slashobserve-replicas down -v --remove-orphans" && ! -e "$RT" ]]; then passed=$((passed + 1)); else failed=$((failed + 1)) && printf 'FAIL down runs compose down on the project and removes the runtime\n  got: %s\n' "$calls"; fi

printf 'replicas-test.sh: %d passed, %d failed\n' "$passed" "$failed"
((failed == 0))
