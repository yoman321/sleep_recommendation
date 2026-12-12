#!/usr/bin/env bash
# Walks through the API against a running gateway: creates a user, adds one row of
# each kind, lists them, then deletes the user (which deletes everything they own).
# Usage: ./scripts/smoke.sh [base-url]   (default http://localhost:8080)
set -euo pipefail
BASE="${1:-http://localhost:8080}"

call() { # method path [json]
  local method=$1 path=$2 body=${3:-}
  local args=(-sS -X "$method" -H 'Content-Type: application/json' -w '\n%{http_code}')
  [ -n "$body" ] && args+=(-d "$body")
  local out code
  out=$(curl "${args[@]}" "$BASE$path")
  code=${out##*$'\n'}
  out=${out%$'\n'*}
  printf '%-6s %-60s %s\n' "$method" "$path" "$code" >&2
  case $code in 2*) ;; *) echo "$out" >&2; exit 1 ;; esac
  echo "$out"
}

call GET /healthz >/dev/null
USER_ID=$(call POST /v1/users '{"display_name":"smoke","timezone":"America/Toronto","prep_minutes":60}' | jq -r .id)
U=/v1/users/$USER_ID
trap 'call DELETE "$U" >/dev/null' EXIT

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
echo "smoke test passed" >&2
