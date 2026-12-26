#!/usr/bin/env bash
# Brings back what is in a backup.
#   ./restore.sh --try FILE       opens it in a database that is thrown away. Nothing here changes.
#   ./restore.sh --replace FILE   puts it in the place of everything that is here now
. "$(dirname "$0")/lib.sh"
load
how=${1:-} file=${2:-}
[ "$how" = --try ] || [ "$how" = --replace ] || fail "say --try or --replace, and which file"
[ -f "$file" ] || fail "there is no file $file"
work=$(mktemp -d)
trial=
clean() { rm -rf "$work"; [ -z "$trial" ] || docker rm -fv "$trial" > /dev/null; }
trap clean EXIT

say "opening the backup"
unseal "$file" | tar -C "$work" -xf - || fail "it cannot be opened. Is BACKUP_KEY the one it was made with?"
for part in manifest counts database files; do [ -s "$work/$part" ] || fail "$part is missing in it"; done

say "trying it"
trial=$(docker run -d --network none -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=trial postgres:18-alpine)
in_trial() { docker exec -i "$trial" "$@"; }
# While it prepares itself it listens only on its socket, so ask over the network.
for _ in $(seq 60); do if in_trial pg_isready -q -h 127.0.0.1 -U postgres -d trial; then break; fi; sleep 1; done
in_trial psql -qX -U postgres trial -c 'CREATE ROLE communityos_app' -c 'CREATE ROLE communityos_api' -c 'CREATE ROLE communityos_owner'
in_trial pg_restore -U postgres -d trial --exit-on-error < "$work/database"
in_trial psql -qXAt -v ON_ERROR_STOP=1 -U postgres trial -c "$counts" | sort > "$work/restored"
diff "$work/counts" "$work/restored" || fail "what came out differs from what went in"
# Every file that the records mention has to be there.
in_trial psql -qXAt -v ON_ERROR_STOP=1 -U postgres trial -c "$stored" | sort > "$work/needed"
tar -tf "$work/files" | sed -n 's|^files/communityos/\(.*[^/]\)$|\1|p' | sort > "$work/there"
missing=$(comm -23 "$work/needed" "$work/there" | wc -l)
[ "$missing" = 0 ] || fail "files are missing in it: $missing"
echo "It is complete: $(tr '\n' ',' < "$work/counts" | sed 's/,$//; s/,/, /g')."
[ "$how" = --replace ] || exit 0

has=$(sed -n 's/^migration //p' "$work/counts")
knows=$(migrate manifest | grep -o '"schema_version": *[0-9]*' | grep -o '[0-9]*$')
[ "$has" -le "$knows" ] || fail "it is from a later release than $RELEASE: $(grep '"release"' "$work/manifest"). Put that release into .env first."
say "stopping the application"
compose up -d --wait postgres storage
compose stop edge web api worker
say "database"
logins
sql postgres -c 'DROP DATABASE communityos WITH (FORCE)' -c 'CREATE DATABASE communityos OWNER communityos_owner'
compose exec -T postgres pg_restore -U postgres -d communityos --exit-on-error < "$work/database"
say "files"
compose exec -T storage sh -c 'rm -rf /data/files/* /data/about/* && tar -C /data -xf -' < "$work/files"
compose restart storage
# Work that was waiting comes from the outbox in the database. What is queued here belongs to later days.
compose up -d --wait redis storage
compose exec -T redis redis-cli FLUSHALL > /dev/null
say "schema of release $RELEASE"
migrate up
compose up -d
./health.sh
say "done. The state is that of $(basename "$file")."
