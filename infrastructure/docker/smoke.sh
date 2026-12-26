#!/usr/bin/env bash
# Checks that the containers of `docker compose --profile app` work together. Needs seeded data.
set -euo pipefail
site=${1:-http://localhost:3000}
fail() { echo "smoke test: $1" >&2; exit 1; }
status() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
json=(-H 'Content-Type: application/json')

[ "$(status --retry 20 --retry-delay 1 --retry-all-errors "$site/login")" = 200 ] || fail "no sign-in page"
[ "$(status "$site/api/v1/me")" = 401 ] || fail "the API is not reachable, or lets strangers in"
[ "$(status "${json[@]}" -H 'Sec-Fetch-Site: cross-site' -d '{}' "$site/api/v1/auth/logout")" = 403 ] ||
  fail "a request from another site was accepted"
[ "$(status "${json[@]}" -H 'X-Forwarded-For: 203.0.113.9' \
  -d '{"email":"resident@example.com","password":"communityos-dev"}' "$site/api/v1/auth/login")" = 200 ] ||
  fail "sign-in does not work"
address=$(docker compose exec -T postgres psql -U postgres communityos -Atc \
  "SELECT ip_address FROM audit.security_events WHERE event_type = 'login' ORDER BY occurred_at DESC LIMIT 1")
if [ -z "$address" ] || [ "$address" = 203.0.113.9 ]; then fail "a client can choose the address on record: $address"; fi
echo "smoke test: passed"
