#!/usr/bin/env bash
# Loses a database on purpose and brings it back twice: to the last moment, and to just before a mistake.
# It uses containers and volumes of its own. Needs `make build` and the services of docker-compose.yml.
#   drill.sh          about a minute
set -euo pipefail
cd "$(dirname "$0")"
root=$(cd ../.. && pwd)
name=recovery-drill
port=${DRILL_PORT:-55432}
send_after=5 # Seconds, in place of the 300 in postgresql.conf.
storage=${S3_ENDPOINT:-http://localhost:7070}

say() { echo "drill: $*"; }
fail() { say "$*" >&2; exit 1; }
clean() {
  docker rm -f "$name-first" "$name-second" "$name-third" > /dev/null 2>&1 || true
  rm -f "${conf:-}"
  docker volume rm -f "$name-data" "$name-archive" "$name-base" "$name-new" "$name-older" > /dev/null 2>&1 || true
}
trap clean EXIT
clean
conf=$(mktemp)
sed "s/^archive_timeout = .*/archive_timeout = $send_after/" postgresql.conf > "$conf"
chmod 644 "$conf"

start() { # name volume
  docker run -d --name "$1" -p "127.0.0.1:$port:5432" -e POSTGRES_PASSWORD=drill -e PGDATA=/data/pg \
    -v "$2:/data" -v "$name-archive:/archive" -v "$conf:/etc/postgresql/postgresql.conf:ro" \
    postgres:18-alpine -c config_file=/etc/postgresql/postgresql.conf > /dev/null
}
ready() { # name
  for _ in $(seq 600); do
    if [ "$(docker exec "$1" psql -h 127.0.0.1 -U postgres -XAtc 'SELECT pg_is_in_recovery()' 2> /dev/null)" = f ]; then return; fi
    sleep 0.1
  done
  docker logs --tail 20 "$1" >&2
  fail "$1 did not start"
}
sql() { docker exec -i -e PGPASSWORD=drill "$1" psql -qXAt -v ON_ERROR_STOP=1 -h 127.0.0.1 -U postgres "${@:2}"; }

say "a database with development data that sends its log away"
docker run --rm -v "$name-archive:/archive" -v "$name-base:/base" -v "$name-new:/new" -v "$name-older:/older" -v "$name-data:/data" postgres:18-alpine \
  chown postgres:postgres /archive /base /new /older /data
start "$name-first" "$name-data"
ready "$name-first"
sql "$name-first" -c "CREATE ROLE communityos_app NOLOGIN" -c "CREATE ROLE communityos_api LOGIN PASSWORD 'drill' IN ROLE communityos_app" \
  -c "CREATE ROLE communityos_owner LOGIN PASSWORD 'drill'" -c "CREATE DATABASE communityos OWNER communityos_owner"
export APP_ENV=development PUBLIC_URL=http://localhost LEAKED_PASSWORDS_URL=off
export DATABASE_URL="postgres://communityos_api:drill@localhost:$port/communityos?sslmode=disable"
export MIGRATION_DATABASE_URL="postgres://communityos_owner:drill@localhost:$port/communityos?sslmode=disable"
export S3_ENDPOINT=$storage S3_BUCKET=communityos S3_ACCESS_KEY=${S3_ACCESS_KEY:-local-storage} S3_SECRET_KEY=${S3_SECRET_KEY:-local-storage-secret}
ENCRYPTION_KEY=$(openssl rand -base64 32)
export ENCRYPTION_KEY
"$root/bin/migrate" up
"$root/bin/migrate" seed > /dev/null
sql "$name-first" communityos -c "CREATE TABLE public.heartbeat (n serial, at timestamptz DEFAULT clock_timestamp())"

say "the nightly copy"
docker exec -u postgres "$name-first" pg_basebackup -U postgres -D /tmp/base -Ft -z -Xnone --checkpoint=fast 2> /dev/null
docker exec "$name-first" cat /tmp/base/base.tar.gz | docker run --rm -i -v "$name-base:/base" postgres:18-alpine sh -c 'cat > /base/base.tar.gz && chown postgres /base/base.tar.gz'

say "people work, somebody makes a mistake, and people work on"
beat() { for _ in $(seq "$1"); do sql "$name-first" communityos -c "INSERT INTO public.heartbeat DEFAULT VALUES"; sleep 0.2; done; }
beat 10
before=$(sql "$name-first" communityos -c "SELECT clock_timestamp()")
units=$(sql "$name-first" communityos -c "SELECT count(*) FROM property.units")
sleep 1
sql "$name-first" communityos -c "UPDATE property.units SET code = 'wrong ' || id"
beat 30

say "the server is gone, with its disk"
last=$(sql "$name-first" communityos -c "SELECT extract(epoch FROM max(at))::bigint FROM public.heartbeat")
docker kill "$name-first" > /dev/null
docker rm -v "$name-first" > /dev/null
docker volume rm "$name-data" > /dev/null

restore() { # container volume target
  docker run --rm -v "$name-base:/base:ro" -v "$2:/data" -u postgres -e TARGET="$3" postgres:18-alpine sh -ec '
    mkdir -m 700 /data/pg && tar -xzf /base/base.tar.gz -C /data/pg && touch /data/pg/recovery.signal
    echo "restore_command = '\''cp /archive/%f %p'\''" >> /data/pg/postgresql.auto.conf
    [ -z "$TARGET" ] || printf "recovery_target_time = '\''%s'\''\nrecovery_target_action = promote\n" "$TARGET" >> /data/pg/postgresql.auto.conf'
  start "$1" "$2"
  ready "$1"
}

say "back to the last moment"
began=$(date +%s)
restore "$name-second" "$name-new" ""
took=$(($(date +%s) - began))
found=$(sql "$name-second" communityos -c "SELECT extract(epoch FROM max(at))::bigint FROM public.heartbeat")
lost=$((last - found))
"$root/bin/migrate" check
"$root/bin/migrate" up > /dev/null
# Twice the time, for a machine that is busy.
[ "$lost" -le $((send_after * 2)) ] || fail "$lost seconds of work are lost, and the log goes away every $send_after"
docker rm -f "$name-second" > /dev/null

say "back to just before the mistake"
restore "$name-third" "$name-older" "$before"
right=$(sql "$name-third" communityos -c "SELECT count(*) FROM property.units WHERE code NOT LIKE 'wrong %'")
[ "$right" = "$units" ] || fail "$right of $units units are right"
[ "$(sql "$name-third" communityos -c "SELECT count(*) FROM public.heartbeat")" = 10 ] || fail "it did not stop at $before"
"$root/bin/migrate" check
say "passed. Lost $lost seconds of work with a log that goes away every $send_after seconds. Back after $took seconds"
