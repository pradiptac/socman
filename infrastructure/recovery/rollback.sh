#!/usr/bin/env bash
# Runs the previous release on the database of this one, with the browser tests of the previous release.
# That is what happens when a release has to be taken back: the images go back, the schema stays.
#   rollback.sh COMMIT     needs `make build` and the services of docker-compose.yml
set -euo pipefail
previous=${1:?say which commit was the previous release}
root=$(cd "$(dirname "$0")/../.." && pwd)
old=$(mktemp -d)
trap 'git -C "$root" worktree remove --force "$old/code"' EXIT
git -C "$root" worktree add --quiet --detach "$old/code" "$previous"
cd "$old/code"
mkdir -p bin
(cd backend && go build -trimpath -o ../bin/ ./cmd/... ./tools/...) &
(cd frontend/apps/web && pnpm install --frozen-lockfile --prefer-offline --silent && pnpm build > /dev/null) &
wait %1
wait %2
# The schema and the data are of this release. Everything else is of the previous one.
cp "$root/bin/migrate" bin/migrate
echo "rollback: $(git rev-parse --short HEAD) runs on schema $(find "$root/backend/migrations" -name '*.up.sql' | sed 's|.*/0*||; s|_.*||' | sort -n | tail -1)"
cd frontend/apps/web
pnpm test:e2e --reporter=line "${@:2}"
