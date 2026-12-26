#!/usr/bin/env bash
# Tries the monitoring against the application of `docker compose --profile app`, which has to run: every part has to
# be found, the numbers have to arrive, and an email has to reach both people.
set -euo pipefail
cd "$(dirname "$0")"
fail() { echo "test: $1" >&2; exit 1; }
work=$(mktemp -d)
export INSTALLATION=monitoring-test APP_NETWORK=communityos_default PROMETHEUS_PORT=9495 GRAFANA_PORT=3495 GRAFANA_PASSWORD=only-for-the-test
export ALERT_FIRST=first@example.com ALERT_SECOND=second@example.com ALERT_FROM=alerts@example.com SMTP_ADDR=mail:1025 SMTP_TLS=false HOST_MOUNT=ro
export MONITOR_DATABASE_URL='postgres://postgres:local-superuser@postgres:5432/communityos?sslmode=disable' BACKUP_DIR=$work
echo "communityos_backup_last_success_timestamp_seconds $(date +%s)" > "$work/x.prom"
cp -R . "$work/monitoring"
cd "$work/monitoring"
echo '- {targets: ["http://edge:3000/login"]}' > targets/website.yml
chmod -R a+rX "$work"
end() {
  code=$?
  [ "$code" = 0 ] || docker compose logs --tail 5 || true
  docker compose down -v --timeout 3 > /dev/null 2>&1 || true
  rm -rf "$work"
}
trap end EXIT
docker compose up -d --quiet-pull

ask() { curl -sf --get "http://localhost:9495/api/v1/$1" "${@:2}"; }
value() { ask query --data-urlencode "query=$1" | jq -r '.data.result[0].value[1] // empty'; }
patiently() {
  for _ in $(seq 45); do
    if "$@"; then return 0; fi
    sleep 2
  done
  return 1
}
six_up() { [ "$(value 'count(up == 1)')" = 6 ]; }
patiently six_up || { ask targets | jq -r '.data.activeTargets[] | "\(.labels.job) \(.health) \(.lastError)"'; fail "a part was not found"; }
website() { [ "$(value 'probe_success{job="website"}')" = 1 ]; }
patiently website || fail "the website was not seen"
for q in pg_up redis_up 'max(dependency_up{name="storage"})' 'max(outbox_oldest_unpublished_seconds) >= bool 0' 'pg_stat_archiver_archived_count >= bool 0' \
  'max(pg_settings_max_connections) > bool 0' 'sum(pg_stat_activity_count) > bool 0' 'pg_settings_archive_timeout_seconds >= bool 0' \
  'pg_database_size_bytes{datname="communityos"} > bool 0' 'redis_memory_max_bytes >= bool 0' 'max(communityos_backup_last_success_timestamp_seconds) > bool 0' \
  'max(node_memory_MemAvailable_bytes) > bool 0' 'max(node_filesystem_avail_bytes{fstype!~"tmpfs|overlay|squashfs"}) > bool 0'; do
  has() { [ "$(value "$q")" = 1 ]; }
  patiently has || fail "nothing says: $q"
done

for person in first second; do
  arrived() {
    local found
    found=$(curl -sf --get localhost:8025/api/v1/search --data-urlencode "query=to:$person@example.com subject:\"Monitoring works\" after:$(date +%Y-%m-%d)" | jq .messages_count)
    [ "${found:-0}" != 0 ]
  }
  patiently arrived || fail "no email reached the $person person"
done
boards() { [ "$(curl -sf -u admin:only-for-the-test http://localhost:3495/api/dashboards/uid/communityos | jq -r .dashboard.title)" = CommunityOS ]; }
patiently boards || fail "the dashboard is missing"
echo "monitoring: every part was found, both people got an email, and the dashboard is there"
