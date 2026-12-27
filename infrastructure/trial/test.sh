#!/usr/bin/env bash
# Sets up a trial on this machine and signs in to it. It uses its own names, ports and folder, and removes them at the
# end. The virus scanner is left out. Real is only what start.sh does before: programs, and the name on the internet.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
fail() { echo "test: $1" >&2; exit 1; }
work=$(mktemp -d)
at=$work/infrastructure
end() {
  code=$?
  if [ -f "$at/dedicated/.env" ]; then
    [ "$code" = 0 ] || run logs --tail 30 || true
    run --profile tools down -v --timeout 5 > /dev/null 2>&1 || true
  fi
  rm -rf "$work"
}
run() { (cd "$at/dedicated" && docker compose -f compose.yml -f ../trial/compose.yml "$@"); }
trap end EXIT

[ -n "${SKIP_BUILD:-}" ] || (cd "$root" && make images RELEASE=trial-test > /dev/null)
mkdir "$at"
cp -R "$root/infrastructure/dedicated" "$root/infrastructure/docker" "$root/infrastructure/trial" "$at/"
rm -rf "$at/dedicated/.env" "$at"/trial/{logins.txt,backups,mailbox,mailbox-key}
# Names that are not on the internet get certificates of a maker of their own, which curl then has to know.
sed -i 's/^COMPOSE_PROFILES=.*/COMPOSE_PROFILES=/' "$at/dedicated/env.example"
printf '%s\n' HTTP_PORT=8480 HTTPS_PORT=8443 HTTPS_SUFFIX=:8443 EDGE_OPTIONS=local_certs "EDGE_CA=$work/ca.crt" PATIENCE=40 >> "$at/dedicated/env.example"
touch "$work/ca.crt"
(
  for _ in $(seq 90); do
    sleep 1
    if run cp edge:/data/caddy/pki/authorities/local/root.crt "$work/ca.new" 2> /dev/null; then mv "$work/ca.new" "$work/ca.crt"; break; fi
  done
) &
export RELEASE=trial-test SKIP_BUILD=yes
"$at/trial/setup.sh" localhost

list=$at/trial/logins.txt
[ "$(stat -c %a "$list")" = 600 ] || fail "others can read the passwords"
[ "$(grep -c '@example.com' "$list")" -gt 50 ] || fail "people are missing"
[ "$(awk '/@example.com/ {print $NF}' "$list" | sort | uniq -d | wc -l)" = 0 ] || fail "two people have the same password"
password() { awk -v who="$1" '$1 == who {print $NF}' "$list"; }
web() { curl -s --cacert "$work/ca.crt" -H 'Content-Type: application/json' -H 'Sec-Fetch-Site: same-origin' "$@"; }
login() { web -o /dev/null -w '%{http_code}' -d "{\"email\":\"$1\",\"password\":\"$2\"}" https://localhost:8443/api/v1/auth/login; }
[ "$(login resident@example.com "$(password resident@example.com)")" = 200 ] || fail "the resident cannot sign in"
[ "$(login resident@example.com communityos-dev)" = 401 ] || fail "the public password of development works"
[ "$(login resident@example.com "$(password guard@example.com)")" = 401 ] || fail "the password of somebody else works"

# Every email stays in the mailbox, which asks who you are.
web -d '{"email":"resident@example.com"}' https://localhost:8443/api/v1/auth/password/forgot > /dev/null
mails() { web -o "$work/mails" -w '%{http_code}' "$@" https://mail.localhost:8443/api/v1/messages; }
[ "$(mails)" = 401 ] || fail "strangers can read the emails"
for _ in $(seq 30); do
  [ "$(mails -u "trial:$(sed -n 's/^MAILBOX_PASSWORD=//p' "$at/dedicated/.env")")" = 200 ] || fail "the mailbox does not open"
  if grep -q resident@example.com "$work/mails"; then break; fi
  sleep 1
done
grep -q resident@example.com "$work/mails" || fail "the email did not arrive"

# Again, as after an update: everything stays.
before=$(sha256sum "$list" "$at/dedicated/.env")
"$at/trial/setup.sh" > /dev/null
[ "$before" = "$(sha256sum "$list" "$at/dedicated/.env")" ] || fail "running it again changed passwords or settings"
[ "$(login resident@example.com "$(password resident@example.com)")" = 200 ] || fail "the resident cannot sign in any more"
[ -z "${KEEP:-}" ] || { trap - EXIT; echo "kept in $work"; }
echo "test: passed"
