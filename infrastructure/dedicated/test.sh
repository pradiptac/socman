#!/usr/bin/env bash
# Tries the whole procedure on this machine: sets up an installation, upgrades it, breaks it and brings it back.
# It uses its own names, ports and folder, and removes them at the end. The virus scanner is left out.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
fail() { echo "test: $1" >&2; exit 1; }
work=$(mktemp -d)
at=$work/infrastructure/dedicated
end() {
  code=$?
  if [ -f "$at/.env" ]; then
    [ "$code" = 0 ] || (cd "$at" && docker compose -f compose.yml logs --tail 40) || true
    (cd "$at" && docker compose -f compose.yml --profile tools down -v --timeout 5 > /dev/null 2>&1) || true
  fi
  rm -rf "$work"
}
trap end EXIT

if [ -z "${SKIP_BUILD:-}" ]; then
  (cd "$root" && make images RELEASE=test-1 > /dev/null)
  (cd "$root" && make images RELEASE=test-2 > /dev/null)
fi
cp -R "$root/infrastructure" "$work/"
rm -f "$at/.env"
cd "$at"

if ./provision.sh 2> /dev/null; then fail "it went on without settings"; fi
[ "$(stat -c %a .env)" = 600 ] || fail ".env can be read by others"
set_() { sed -i "s|^$1=.*|$1=$2|" .env; }
set_ INSTALLATION communityos-test
set_ RELEASE test-1
set_ BACKEND_IMAGE communityos-backend
set_ WEB_IMAGE communityos-web
set_ DOMAIN localhost
set_ MODULES gate,accounts
set_ SMTP_ADDR mail.invalid:587
set_ BACKUP_DIR "$work/backups"
set_ COMPOSE_PROFILES ""
# Names that are not on the internet get certificates of a maker of their own, which curl then has to know.
printf '%s\n' HTTP_PORT=8480 HTTPS_PORT=8443 HTTPS_SUFFIX=:8443 EDGE_OPTIONS=local_certs "EDGE_CA=$work/ca.crt" PATIENCE=40 SKIP_PULL=yes >> .env
run() { docker compose -f compose.yml "$@"; }
sql() { run exec -T postgres psql -qXAt -v ON_ERROR_STOP=1 -U postgres communityos -c "$1"; }
(
  for _ in $(seq 60); do
    sleep 1
    if run cp edge:/data/caddy/pki/authorities/local/root.crt "$work/ca.new" 2> /dev/null; then mv "$work/ca.new" "$work/ca.crt"; break; fi
  done
) &
touch "$work/ca.crt"

./provision.sh first@example.com "First Person" | tee "$work/log"
grep -q '"release": "test-1"' "$work/log" || fail "it does not say which release runs"
grep -q '"kind": "dedicated"' "$work/log" || fail "it is not the installation of one customer"
if grep -q '"clubs"' "$work/log"; then fail "it has a part that was not agreed"; fi
secrets=$(grep -E '^(ENCRYPTION_KEY|API_DB_PASSWORD|BACKUP_KEY)=' .env)
./provision.sh > /dev/null
[ "$secrets" = "$(grep -E '^(ENCRYPTION_KEY|API_DB_PASSWORD|BACKUP_KEY)=' .env)" ] || fail "running it again changed the secrets"
[ "$(curl -s -o /dev/null -w '%{http_code}' --cacert "$work/ca.crt" -H 'Content-Type: application/json' -H 'Sec-Fetch-Site: cross-site' -d '{}' \
  https://localhost:8443/api/v1/auth/logout)" = 403 ] || fail "a request from another site was accepted"

# Through the address that browsers use, with a signature like theirs.
file() {
  curl -sf --cacert "$work/ca.crt" --aws-sigv4 aws:amz:us-east-1:s3 \
    -u "$(sed -n 's/^STORAGE_ACCESS_KEY=//p' .env):$(sed -n 's/^STORAGE_SECRET_KEY=//p' .env)" "$@" https://files.localhost:8443/communityos/a/kept
}
echo "keep me" > "$work/kept"
file -T "$work/kept" -H 'Content-Type: image/png' || fail "the storage does not take a file"
# The records know about it, as they do of a file that someone uploaded.
sql "WITH account AS (INSERT INTO platform.tenants (code, name, tenant_type, timezone, default_currency)
    VALUES ('test', 'Test', 'direct_customer', 'Asia/Kolkata', 'INR') RETURNING id),
  society AS (INSERT INTO platform.societies (tenant_id, code, name, jurisdiction_code, timezone, currency)
    SELECT id, 'test', 'Test', 'IN-KA', 'Asia/Kolkata', 'INR' FROM account RETURNING tenant_id, id)
  INSERT INTO documents.files (tenant_id, society_id, storage_key, file_name, content_type, size_bytes, sha256, uploaded_by)
  SELECT s.tenant_id, s.id, 'a/kept', 'kept.png', 'image/png', 8, sha256('keep me'), u.id FROM society s, identity.users u"
./upgrade.sh test-2 | tee "$work/log"
grep -q '"release": "test-2"' "$work/log" || fail "the upgrade did not arrive"
grep -qx RELEASE=test-2 .env || fail "the new release is not in .env"
backup=$(ls "$work"/backups/*.backup)
if grep -aq first@example.com "$backup"; then fail "the backup can be read by anyone"; fi

# After the accident: a person and a file are gone.
sql "UPDATE identity.users SET display_name = 'Somebody else'"
if file -X DELETE 2> /dev/null; then fail "files can be deleted from outside"; fi
run exec -T storage rm -r /data/files/communityos/a /data/about/communityos/a
if file > /dev/null; then fail "the file is still there"; fi
if ./backup.sh 2> "$work/log"; then fail "a backup without a file counts as good"; fi
grep -q "files are missing in it: 1" "$work/log" || fail "it does not say what is wrong with the backup"
[ "$(find "$work/backups" -name '*.backup' | wc -l)" = 1 ] || fail "a bad backup was kept as a good one"
sed 's/^BACKUP_KEY=.*/BACKUP_KEY=wrong/' .env > "$work/wrong" && cp .env "$work/right" && cp "$work/wrong" .env
if ./restore.sh --try "$backup" 2> /dev/null; then fail "it opened with a wrong key"; fi
cp "$work/right" .env
./restore.sh --replace "$backup"
[ "$(sql 'SELECT display_name FROM identity.users')" = "First Person" ] || fail "the person did not come back"
[ "$(file -w '%{content_type}')" = "keep me
image/png" ] || fail "the file did not come back as it was"
echo "test: passed"
