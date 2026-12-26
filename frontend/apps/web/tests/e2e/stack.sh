#!/usr/bin/env bash
# Runs the built application on its own database, which it creates again each time. Your development data
# is not touched. Needs `make build` and the services of docker-compose.yml.
set -euo pipefail
web_port=$1
root=$(cd "$(dirname "$0")/../../../../.." && pwd)
name=communityos_e2e
admin=${TEST_DATABASE_URL:-postgres://postgres:local-superuser@localhost:5432/postgres?sslmode=disable}
at=${admin#*@}
host=${at%%/*}

psql_admin() { docker run --rm --network host postgres:18-alpine psql -qX -v ON_ERROR_STOP=1 "$admin" "$@"; }
psql_admin -c "DROP DATABASE IF EXISTS $name WITH (FORCE)" -c "CREATE DATABASE $name OWNER communityos_owner"

export APP_ENV=development PUBLIC_URL=http://localhost:$web_port API_URL=http://localhost:18080
export HTTP_ADDR=:18080 OPS_ADDR=:19090 TRUSTED_PROXIES=127.0.0.1/32,::1/128
export DATABASE_URL="postgres://communityos_api:local-api@$host/$name?sslmode=disable"
export MIGRATION_DATABASE_URL="postgres://communityos_owner:local-owner@$host/$name?sslmode=disable"
export REDIS_URL=redis://localhost:6379/8 SMTP_ADDR=localhost:1025
export S3_ENDPOINT=http://localhost:7070 S3_BUCKET=communityos S3_ACCESS_KEY=local-storage S3_SECRET_KEY=local-storage-secret
# Messages to phones and devices go to the mailbox for tests.
export SMS_PROVIDER=simulator WHATSAPP_PROVIDER=simulator PUSH_PROVIDER=simulator
export LEAKED_PASSWORDS_URL=off
ENCRYPTION_KEY=$(openssl rand -base64 32)
export ENCRYPTION_KEY

"$root/bin/migrate" up
"$root/bin/migrate" seed
trap 'kill $(jobs -p) 2>/dev/null || true' EXIT
"$root/bin/api" &
OPS_ADDR=:19091 "$root/bin/worker" &

app=$root/frontend/apps/web/.next
mkdir -p "$app/standalone/.next/static" "$app/standalone/public"
cp -r "$app/static/." "$app/standalone/.next/static/"
cp -r "$app/../public/." "$app/standalone/public/"
HOSTNAME=localhost PORT=$web_port node "$app/standalone/server.js" &
wait -n
