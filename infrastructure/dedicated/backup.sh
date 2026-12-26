#!/usr/bin/env bash
# Makes one encrypted file with the database and all files, tries it, and removes those that are too old.
# Run it each night: see docs/runbooks/dedicated-installation.md.
. "$(dirname "$0")/lib.sh"
load
[ -n "${BACKUP_KEY:-}" ] || fail "BACKUP_KEY is not set in .env"
[ -d "$BACKUP_DIR" ] || fail "$BACKUP_DIR is not there. Is it mounted?"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
name=$INSTALLATION-$(date -u +%Y%m%dT%H%M%SZ)

say "database"
# The numbers and the copy come from the same moment, whatever people do meanwhile.
compose exec -T postgres psql -qXAt -v ON_ERROR_STOP=1 -U postgres communityos > "$work/database" <<SQL
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SELECT pg_export_snapshot() AS moment \\gset
\\setenv MOMENT :moment
\\o /tmp/counts
$counts;
\\o
\\! pg_dump -U postgres -Fc --snapshot="\$MOMENT" communityos
COMMIT;
SQL
compose exec -T postgres sh -c 'cat /tmp/counts && rm /tmp/counts' | sort > "$work/counts"
[ -s "$work/counts" ] || fail "the database could not be counted"
# Files never change once they are there. Those that arrive during the copy are extra, and do no harm.
say "files"
compose exec -T storage tar -C /data -cf - files about > "$work/files"
migrate manifest > "$work/manifest"

say "encrypting"
# If something is wrong with it, it stays under this name until the next one. It may still help after an accident.
untried=$BACKUP_DIR/$INSTALLATION.incomplete
tar -C "$work" -cf - manifest counts database files | seal "$untried"
./restore.sh --try "$untried"
mv "$untried" "$BACKUP_DIR/$name.backup"
# Only after a new one is known to be good, and only our own.
find "$BACKUP_DIR" -maxdepth 1 -name "$INSTALLATION-*.backup" -mtime "+$KEEP_BACKUPS_DAYS" -print -delete | sed 's/^/removed /'
# For the monitoring, which writes to people when this gets old.
echo "communityos_backup_last_success_timestamp_seconds $(date +%s)" > "$BACKUP_DIR/$INSTALLATION.prom.new"
mv "$BACKUP_DIR/$INSTALLATION.prom.new" "$BACKUP_DIR/$INSTALLATION.prom"
say "made $BACKUP_DIR/$name.backup"
