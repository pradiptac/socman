#!/usr/bin/env bash
# Fills its own database with a large customer base, then uses the built server like many people at once.
#   test.sh fill [-societies 200 …]     about 5 minutes and 15 GB
#   test.sh run  [-people 1000 -for 1m …]
# Needs `make build` and the services of docker-compose.yml.
set -euo pipefail
what=$1
shift
root=$(cd "$(dirname "$0")/../../.." && pwd)
name=communityos_load
admin=${TEST_DATABASE_URL:-postgres://postgres:local-superuser@localhost:5432/postgres?sslmode=disable}
at=${admin#*@}
host=${at%%/*}
export LOAD_DATABASE_URL="${admin%@*}@$host/$name?sslmode=disable"
export APP_ENV=development PUBLIC_URL=http://localhost:18081 HTTP_ADDR=:18081 OPS_ADDR=:19190 LOG_LEVEL=warn
export DATABASE_URL="postgres://communityos_api:local-api@$host/$name?sslmode=disable${LOAD_POOL:+&pool_max_conns=$LOAD_POOL}"
export MIGRATION_DATABASE_URL="postgres://communityos_owner:local-owner@$host/$name?sslmode=disable"
export REDIS_URL=redis://localhost:6379/7 SMTP_ADDR=localhost:1025 LEAKED_PASSWORDS_URL=off
export S3_ENDPOINT=http://localhost:7070 S3_BUCKET=communityos S3_ACCESS_KEY=local-storage S3_SECRET_KEY=local-storage-secret
ENCRYPTION_KEY=$(openssl rand -base64 32)
export ENCRYPTION_KEY

if [ "$what" = fill ]; then
  docker run --rm --network host postgres:18-alpine psql -qX -v ON_ERROR_STOP=1 "$admin" \
    -c "DROP DATABASE IF EXISTS $name WITH (FORCE)" -c "CREATE DATABASE $name OWNER communityos_owner"
  "$root/bin/migrate" up
  exec "$root/bin/loadtest" "$@" fill
fi
"$root/bin/api" >"${LOAD_LOG:-/dev/null}" 2>&1 &
trap 'kill $(jobs -p) 2>/dev/null || true' EXIT
OPS_ADDR=:19191 "$root/bin/worker" >/dev/null 2>&1 &
for _ in $(seq 50); do curl -fsS -o /dev/null localhost:19190/readyz 2>/dev/null && break; sleep 0.2; done
"$root/bin/loadtest" "$@" run
