#!/usr/bin/env bash
# Sets up the installation of one customer on this server. It can run again: what is there stays.
#   ./provision.sh                                       after filling in .env
#   ./provision.sh you@example.com "Your Name"           also invites the first person of our staff
. "$(dirname "$0")/lib.sh"

if [ ! -f .env ]; then
  cp env.example .env
  fail "I made .env. Fill in what stands above the secrets, and run this again."
fi
load
# A secret that is lost with the server cannot be made again, so nothing is replaced here.
fresh() { [ -n "${!1:-}" ] || put "$1" "$2"; }
fresh POSTGRES_PASSWORD "$(openssl rand -hex 24)"
fresh OWNER_DB_PASSWORD "$(openssl rand -hex 24)"
fresh API_DB_PASSWORD "$(openssl rand -hex 24)"
fresh STORAGE_ACCESS_KEY "$(openssl rand -hex 10)"
fresh STORAGE_SECRET_KEY "$(openssl rand -hex 24)"
fresh BACKUP_KEY "$(openssl rand -hex 32)"
fresh ENCRYPTION_KEY "$(openssl rand -base64 32)"
mkdir -p "$BACKUP_DIR"

say "database and storage"
compose up -d --wait postgres redis storage
logins
say "schema and parts"
migrate up
# A trial has invented customers with plans, like the shared installation.
[ -n "${TRIAL:-}" ] || migrate dedicate -modules "${MODULES:-}"
say "application"
compose up -d
if [ $# -ge 2 ]; then migrate platform-user -email "$1" -name "$2"; fi
./health.sh
say "done. Keep a copy of BACKUP_KEY and ENCRYPTION_KEY from .env away from this server."
