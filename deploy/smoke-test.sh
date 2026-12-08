#!/usr/bin/env bash
# Sirf padhne wale checks (GET). NSE ko kuch nahi, koi token nahi, DB me kuch nahi likhta.
#
#   bash deploy/smoke-test.sh                          # https://api.ipolagao.com
#   bash deploy/smoke-test.sh http://127.0.0.1:8000    # server par, Nginx ke bina
#
# Koi check FAIL = exit 1.
set -uo pipefail
BASE=${1:-https://api.ipolagao.com}
BASE=${BASE%/}
command -v curl >/dev/null || { echo "curl nahi" >&2; exit 2; }

FAILS=0
pass() { printf 'PASS  %s\n' "$1"; }
fail() { printf 'FAIL  %s\n' "$1"; FAILS=$((FAILS + 1)); }
BODY=$(mktemp); HDRS=$(mktemp); trap 'rm -f "$BODY" "$HDRS"' EXIT

# get <path>: status code echo karta hai; body $BODY me, headers $HDRS me.
get() {
  curl -sS -o "$BODY" -D "$HDRS" --max-time 15 -w '%{http_code}' "$BASE$1" 2>/dev/null || echo 000
}
expect() { # naam path code [body me ye text]
  local code; code=$(get "$2")
  if [ "$code" != "$3" ]; then fail "$1: $2 -> $code (chahiye $3)"; return; fi
  if [ -n "${4:-}" ] && ! grep -q "$4" "$BODY"; then fail "$1: $2 body me '$4' nahi"; return; fi
  pass "$1: $2 -> $code"
}

echo "Smoke test: $BASE"
expect "liveness"   /health                200 '"ok"'
expect "readiness"  /health/ready          200 '"ready"'
expect "ipos"       '/api/v1/ipos?limit=1' 200 '"data"'
expect "calendar"   /api/v1/calendar       200 '"data"'
expect "me bina token" /api/v1/me          401 '"error"'

case "$BASE" in
  https://*)
    get /health >/dev/null
    if grep -qi '^strict-transport-security:' "$HDRS"; then pass "HSTS header"; else fail "HSTS header nahi"; fi
    if grep -qi '^x-content-type-options: *nosniff' "$HDRS"; then pass "nosniff header"; else fail "X-Content-Type-Options nahi"; fi
    host=${BASE#https://}
    code=$(curl -sS -o /dev/null --max-time 15 -w '%{http_code} %{redirect_url}' "http://$host/health" 2>/dev/null || echo 000)
    case "$code" in
      301\ https://*) pass "http -> https redirect" ;;
      *) fail "http://$host/health -> $code (chahiye 301 https)" ;;
    esac
    ;;
  *) echo "SKIP  HSTS / redirect (https URL nahi)" ;;
esac

echo
if [ "$FAILS" -eq 0 ]; then echo "Sab PASS."; else echo "$FAILS FAIL."; exit 1; fi
