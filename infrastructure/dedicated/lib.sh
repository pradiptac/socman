# Shared by the scripts beside it. It reads .env and brings what each of them needs.
# shellcheck shell=bash
set -euo pipefail
umask 077
cd "$(dirname "${BASH_SOURCE[0]}")"

fail() { echo "$(basename "$0"): $1" >&2; exit 1; }
say() { echo "== $1"; }

load() {
  [ -f .env ] || fail "there is no .env here. Run provision.sh first."
  set -a
  # shellcheck disable=SC1091
  . ./.env
  set +a
  for name in INSTALLATION RELEASE BACKEND_IMAGE WEB_IMAGE DOMAIN SMTP_ADDR MAIL_FROM BACKUP_DIR KEEP_BACKUPS_DAYS; do
    [ -n "${!name:-}" ] || fail "$name is not set in .env"
  done
  [[ $KEEP_BACKUPS_DAYS =~ ^[1-9][0-9]*$ ]] || fail "KEEP_BACKUPS_DAYS must be a number of days"
}

# A trial has a few parts more: see infrastructure/trial.
compose() { docker compose -f compose.yml ${TRIAL:+-f ../trial/compose.yml} "$@"; }
migrate() { compose run --rm -T migrate migrate "$@"; }
sql() { compose exec -T postgres psql -qXAt -v ON_ERROR_STOP=1 -U postgres "$@"; }

# Writes one setting into .env, and into this script.
put() {
  local name=$1 value=$2 line
  while IFS= read -r line; do
    if [[ $line == "$name="* ]]; then printf '%s=%s\n' "$name" "$value"; else printf '%s\n' "$line"; fi
  done < .env > .env.new
  mv .env.new .env
  export "$name=$value"
}

# The logins of the database. They are not part of a backup.
logins() {
  sql communityos <<SQL
DO \$\$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'communityos_app') THEN CREATE ROLE communityos_app NOLOGIN; END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'communityos_api') THEN CREATE ROLE communityos_api LOGIN IN ROLE communityos_app; END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'communityos_owner') THEN CREATE ROLE communityos_owner LOGIN; END IF;
END \$\$;
ALTER ROLE communityos_api PASSWORD '$API_DB_PASSWORD';
ALTER ROLE communityos_owner PASSWORD '$OWNER_DB_PASSWORD';
ALTER DATABASE communityos OWNER TO communityos_owner;
SQL
}

seal() { gpg --batch --quiet --yes --pinentry-mode loopback --passphrase-fd 3 --symmetric --cipher-algo AES256 --output "$1" 3<<<"$BACKUP_KEY"; }
unseal() { gpg --batch --quiet --pinentry-mode loopback --passphrase-fd 3 --decrypt "$1" 3<<<"$BACKUP_KEY"; }

# A few numbers by which a restored copy is compared with the original. The scripts beside
# this one use them.
# shellcheck disable=SC2034
counts="SELECT 'migration ' || version FROM schema_migrations
  UNION ALL SELECT 'accounts ' || count(*) FROM platform.tenants
  UNION ALL SELECT 'societies ' || count(*) FROM platform.societies
  UNION ALL SELECT 'people ' || count(*) FROM identity.users
  UNION ALL SELECT 'files ' || count(*) FROM documents.files"
# shellcheck disable=SC2034
stored="SELECT storage_key FROM documents.files"
