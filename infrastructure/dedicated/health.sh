#!/usr/bin/env bash
# Says whether this installation works, and what runs here. It changes nothing, and fails if something is wrong.
. "$(dirname "$0")/lib.sh"
load
wrong=0
check() { if [ "$2" = "$3" ]; then echo "ok     $1"; else echo "WRONG  $1: $2, not $3"; wrong=1; fi; }
site=https://$DOMAIN${HTTPS_SUFFIX:-}
status() { curl -s -o /dev/null -m 10 -w '%{http_code}' ${EDGE_CA:+--cacert "$EDGE_CA"} "$@" || true; }
# The edge is the one container with a program for this that also reaches the private ports.
ready() { compose exec -T edge wget -q -T 5 -O - "http://$1:9090/readyz" > /dev/null 2>&1 && echo ready || echo "no answer"; }

# After a start the parts need a moment, and the certificate may take a minute.
for _ in $(seq "${PATIENCE:-60}"); do
  if [ "$(status "$site/login")" = 200 ] && [ "$(ready api)" = ready ] && [ "$(ready worker)" = ready ]; then break; fi
  sleep 1
done
check "sign-in page" "$(status "$site/login")" 200
check "the API refuses strangers" "$(status "$site/api/v1/me")" 401
check "api" "$(ready api)" ready
check "worker" "$(ready worker)" ready
# Without a signature the storage must not hand out anything.
check "files are private" "$(status "https://files.$DOMAIN${HTTPS_SUFFIX:-}/communityos/")" 403
if [[ ${COMPOSE_PROFILES:-} == *scanner* ]]; then
  check "virus scanner" "$(compose ps --format '{{.Health}}' scanner)" healthy
fi
manifest=$(migrate manifest)
expected=$(grep -o '"schema_version": *[0-9]*' <<<"$manifest" | grep -o '[0-9]*$')
check "database version" "$(sql communityos -c 'SELECT version FROM schema_migrations WHERE NOT dirty')" "$expected"
newest=$(find "$BACKUP_DIR" -maxdepth 1 -name '*.backup' -mtime -2 2>/dev/null | wc -l)
if [ "$newest" -gt 0 ]; then echo "ok     backup from the last two days"; else echo "LOOK   there is no backup from the last two days"; fi
echo "ok     disk: $(df -h --output=pcent . | tail -1 | tr -d ' ') used"

echo
echo "What runs here. Enter the release under Installations:"
echo "$manifest"
[ "$wrong" = 0 ] || fail "something is wrong. See docs/runbooks/dedicated-installation.md."
