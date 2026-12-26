#!/usr/bin/env bash
# Brings this installation to another release: ./upgrade.sh 0.12.0
# People can go on working until the last step, which takes some seconds.
. "$(dirname "$0")/lib.sh"
load
to=${1:-}
[ -n "$to" ] || fail "say which release"
from=$RELEASE
[ "$to" != "$from" ] || fail "release $to runs here already"

say "fetching release $to"
export RELEASE=$to
[ -n "${SKIP_PULL:-}" ] || compose pull --quiet migrate api worker web
# It has to be the release that it says it is, before anything changes.
[[ $(migrate manifest) == *"\"release\": \"$to\""* ]] || fail "the image of $to says that it is another release"
export RELEASE=$from
./backup.sh

export RELEASE=$to
say "schema"
migrate up || fail "the schema was not changed completely. Release $from still runs. See docs/runbooks/migrations.md."
put RELEASE "$to"
say "application"
compose up -d
if ! ./health.sh; then
  fail "release $to does not work here. To go back: put RELEASE=$from into .env and run: docker compose -f compose.yml up -d"
fi
say "done: $from became $to"
