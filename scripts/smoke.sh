#!/usr/bin/env bash
# Walks through the API against a running gateway: makes a user and a token with
# the gateway's CLI, adds one row of each kind, lists them, checks that a call
# without the token is refused, then deletes the user (which deletes everything
# they own, the token included).
# The CLI uses DATABASE_URL, so the gateway must run on the same database.
# Usage: ./scripts/smoke.sh [base-url]   (default http://localhost:8080)
set -euo pipefail
BASE="${1:-http://localhost:8080}"
GATEWAY_DIR="$(cd "$(dirname "$0")/../gateway" && pwd)"

admin() { (cd "$GATEWAY_DIR" && go run ./cmd/gateway "$@"); }

call() { # method path [json]
  local method=$1 path=$2 body=${3:-}
  # The token goes in through a file descriptor, so it never shows in the process list.
  local args=(-sS -X "$method" -H 'Content-Type: application/json' -H @<(printf 'Authorization: Bearer %s\n' "$TOKEN") -w '\n%{http_code}')
  [ -n "$body" ] && args+=(-d "$body")
  local out code
  out=$(curl "${args[@]}" "$BASE$path")
  code=${out##*$'\n'}
  out=${out%$'\n'*}
  printf '%-6s %-60s %s\n' "$method" "$path" "$code" >&2
  case $code in 2*) ;; *) echo "$out" >&2; exit 1 ;; esac
  echo "$out"
}

expect() { # status method path: a call without the token
  local want=$1 method=$2 path=$3 code
  code=$(curl -sS -o /dev/null -w '%{http_code}' -X "$method" "$BASE$path")
  printf '%-6s %-60s %s (no token)\n' "$method" "$path" "$code" >&2
  [ "$code" = "$want" ] || { echo "expected $want, got $code" >&2; exit 1; }
}

TOKEN=
cleanup() {
  if [ -n "$TOKEN" ]; then
    call DELETE "$U" >/dev/null
  elif [ -n "${USER_ID:-}" ]; then
    echo "no token, so user $USER_ID was left in the database" >&2
  fi
}
trap cleanup EXIT
USER_ID=$(admin user create --name smoke --timezone America/Toronto)
U=/v1/users/$USER_ID
TOKEN=$(admin token create --user "$USER_ID" --name smoke)

expect 200 GET /healthz
expect 401 GET "$U"
expect 401 GET "$U/workouts"
# Email sign-in needs no token; an unknown email is the one 401 (plans/email-auth.md).
code=$(curl -sS -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' \
  -d '{"email":"smoke-nobody@example.com","password":"not-a-real-password"}' "$BASE/v1/auth/login")
printf '%-6s %-60s %s (no token)\n' POST /v1/auth/login "$code" >&2
[ "$code" = 401 ] || { echo "expected 401, got $code" >&2; exit 1; }

call POST $U/connections '{"provider":"oura","scopes":["daily","heartrate"]}' >/dev/null
SLEEP_ID=$(call POST $U/sleep-sessions '{"source":"oura","source_id":"smoke-sleep-1","day":"2026-12-12","start_at":"2026-12-11T23:05:00-05:00","end_at":"2026-12-12T06:50:00-05:00","tz":"America/Toronto","sleep_type":"long_sleep","total_sleep_seconds":25800,"deep_seconds":5400,"rem_seconds":6000,"latency_seconds":600,"efficiency":90}' | jq -r .id)
# Same source_id again: updates the row instead of duplicating it (200, not 201).
call POST $U/sleep-sessions '{"source":"oura","source_id":"smoke-sleep-1","day":"2026-12-12","start_at":"2026-12-11T23:05:00-05:00","end_at":"2026-12-12T06:50:00-05:00","tz":"America/Toronto","efficiency":91}' >/dev/null
call POST $U/workouts '{"source":"whoop","source_id":"smoke-w-1","sport":"weightlifting","start_at":"2026-12-12T18:30:00-05:00","end_at":"2026-12-12T19:30:00-05:00","tz":"America/Toronto","strain":11.2,"avg_heart_rate":128,"max_heart_rate":165}' >/dev/null
call POST $U/busy-blocks '{"source":"gcal","source_id":"smoke-b-1","start_at":"2026-12-13T07:30:00-05:00","end_at":"2026-12-13T08:00:00-05:00","tz":"America/Toronto"}' >/dev/null
call POST $U/daily-scores '{"source":"oura","source_id":"smoke-d-1","day":"2026-12-12","kind":"sleep","score":84,"contributors":{"deep_sleep":78,"rem_sleep":85,"latency":90}}' >/dev/null
call POST $U/manual-logs '{"source":"dashboard","kind":"caffeine","occurred_at":"2026-12-12T15:00:00-05:00","tz":"America/Toronto","value":80}' >/dev/null
call POST $U/nights "{\"day\":\"2026-12-12\",\"main_sleep_id\":\"$SLEEP_ID\",\"label_version\":\"0.1\",\"labels\":{\"busy_hours_today\":7}}" >/dev/null
call POST $U/recommendations '{"night":"2026-12-13","engine_version":"rules-1.0","confidence":"moderate","plan":{"bedtime_target":"22:45","workout_cutoff":"18:30","caffeine_cutoff":"13:00","reasons":[],"warnings":[]}}' >/dev/null

for r in connections sleep-sessions workouts busy-blocks daily-scores manual-logs nights recommendations; do
  n=$(call GET "$U/$r" | jq '.items | length')
  [ "$n" = 1 ] || { echo "expected 1 $r, got $n" >&2; exit 1; }
done
call GET "$U/sleep-sessions/$SLEEP_ID" | jq '{start_at, end_at, tz, efficiency}'
# Creating and listing users is not an HTTP route any more.
code=$(curl -sS -o /dev/null -w '%{http_code}' -H @<(printf 'Authorization: Bearer %s\n' "$TOKEN") "$BASE/v1/users")
printf '%-6s %-60s %s\n' GET /v1/users "$code" >&2
[ "$code" = 404 ] || { echo "expected 404 for GET /v1/users, got $code" >&2; exit 1; }
# The page's own routes (plans/web-app.md): a CLI user has no login yet.
expect 401 GET /v1/me/login
[ "$(call GET /v1/me/login | jq -c .)" = '{"email":null,"has_password":false}' ] || { echo "expected no login" >&2; exit 1; }
# Logout ends only the token that calls it: a second token logs out, the first still works.
MAIN=$TOKEN
TOKEN=$(admin token create --user "$USER_ID" --name smoke-logout)
call POST /v1/me/logout >/dev/null
code=$(curl -sS -o /dev/null -w '%{http_code}' -H @<(printf 'Authorization: Bearer %s\n' "$TOKEN") "$BASE/v1/me")
printf '%-6s %-60s %s (logged out)\n' GET /v1/me "$code" >&2
TOKEN=$MAIN
[ "$code" = 401 ] || { echo "expected 401 after logout, got $code" >&2; exit 1; }
call GET /v1/me >/dev/null
# Google Calendar (plans/day-plan.md): the user routes need the token; the
# callback does not. Without GCAL_* set they answer 503, with it 200 and 400.
expect 401 GET "$U/connections/gcal/authorize"
code=$(curl -sS -o /dev/null -w '%{http_code}' -H @<(printf 'Authorization: Bearer %s\n' "$TOKEN") "$BASE$U/connections/gcal/authorize")
printf '%-6s %-60s %s\n' GET "$U/connections/gcal/authorize" "$code" >&2
case $code in 200|503) ;; *) echo "expected 200 or 503, got $code" >&2; exit 1 ;; esac
code=$(curl -sS -o /dev/null -w '%{http_code}' "$BASE/v1/oauth/gcal/callback?state=smoke-no-such-state")
printf '%-6s %-60s %s (no token)\n' GET /v1/oauth/gcal/callback "$code" >&2
case $code in 303|400|503) ;; *) echo "expected 400, 303 or 503, got $code" >&2; exit 1 ;; esac
echo "smoke test passed" >&2
