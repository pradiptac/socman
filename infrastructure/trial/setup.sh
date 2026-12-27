#!/usr/bin/env bash
# Builds and starts the trial from this copy of the software, and fills it with invented people. Run it again after
# `git pull` to bring the trial up to date: its data and passwords stay.
#   setup.sh trial.example.com    the address is needed the first time only
set -euo pipefail
umask 077
cd "$(dirname "$0")"
say() { echo "== $1"; }
env=../dedicated/.env
release=${RELEASE:-trial-$(git rev-parse --short HEAD)}

if [ ! -f "$env" ]; then
  [ -n "${1:-}" ] || { echo "setup.sh: say at which address" >&2; exit 1; }
  {
    # The scanner stands in env.example already.
    grep -vE '^(INSTALLATION|RELEASE|BACKEND_IMAGE|WEB_IMAGE|DOMAIN|SMTP_ADDR|MAIL_FROM|BACKUP_DIR)=' ../dedicated/env.example
    echo "INSTALLATION=communityos-trial"
    echo "RELEASE=$release"
    echo "BACKEND_IMAGE=communityos-backend"
    echo "WEB_IMAGE=communityos-web"
    echo "DOMAIN=$1"
    echo "SMTP_ADDR=mailbox:1025"
    echo "MAIL_FROM=\"CommunityOS trial <no-reply@example.com>\""
    # Nothing here is real, so a copy on another machine is not needed.
    echo "BACKUP_DIR=$PWD/backups"
    echo "TRIAL=yes"
    echo "MAILBOX_PASSWORD=$(openssl rand -hex 8)"
  } > "$env.new"
  mv "$env.new" "$env"
fi
if [ ! -f mailbox-key/mailbox.key ]; then
  mkdir -p mailbox mailbox-key
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 365 -subj /CN=mailbox \
    -addext subjectAltName=DNS:mailbox -keyout mailbox-key/mailbox.key -out mailbox/mailbox.crt 2> /dev/null
  # The application does not run as root, and has to read this one.
  chmod 755 mailbox
  chmod 644 mailbox/mailbox.crt
fi

if [ -z "${SKIP_BUILD:-}" ]; then
  say "building, which takes some minutes"
  make -s -C ../.. images RELEASE="$release" > /dev/null
fi
cd ../dedicated
# shellcheck source=../dedicated/lib.sh
. ./lib.sh
load
put RELEASE "$release"
# The first time the virus scanner is not ready yet, which counts as a fault there. It is looked at again below.
./provision.sh > ../trial/setup.log 2>&1 || true
if [[ ${COMPOSE_PROFILES:-} == *scanner* ]]; then
  say "virus scanner, which fetches its signatures first"
  compose up -d --wait --wait-timeout 900 scanner > /dev/null 2>&1 || true
fi
load
./health.sh || { tail -20 ../trial/setup.log; fail "the trial does not work yet. See docs/runbooks/trial.md."; }

list=../trial/logins.txt
site=https://$DOMAIN${HTTPS_SUFFIX:-}
if [ ! -f "$list" ]; then
  say "invented people"
  {
    echo "The trial:    $site"
    echo "All emails:   https://mail.$DOMAIN${HTTPS_SUFFIX:-}   name: trial   password: $MAILBOX_PASSWORD"
    echo
    migrate trial
  } > "$list.new"
  mv "$list.new" "$list"
fi
echo
echo "The trial is at $site"
echo "Everybody's sign-in:  cat $(realpath "$list")"
