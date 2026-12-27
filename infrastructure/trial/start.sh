#!/usr/bin/env bash
# Turns a new server with Ubuntu 24.04 into the trial. docs/runbooks/trial.md says how to use it.
#   start.sh                      at an address made from the number of the server
#   start.sh trial.example.com    at a name of your own, which leads to this server together with files. and mail.
set -euo pipefail
from=https://github.com/pradiptac/socman.git
to=/opt/communityos
# All of it is read before anything runs, because it comes through a pipe.
main() {
  [ "$(id -u)" = 0 ] || { echo "Run it as root, with sudo in front." >&2; exit 1; }

  echo "== programs"
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -q > /dev/null
  apt-get install -yq docker.io docker-buildx docker-compose-v2 git make curl openssl gpg unattended-upgrades > /dev/null
  systemctl enable --now docker > /dev/null 2>&1
  # Building the web application needs more memory than a small server has.
  if [ -z "$(swapon --show)" ]; then
    fallocate -l 4G /swapfile
    chmod 600 /swapfile
    mkswap /swapfile > /dev/null
    swapon /swapfile
    echo "/swapfile none swap sw 0 0" >> /etc/fstab
  fi

  echo "== software"
  if [ -d "$to/.git" ]; then git -C "$to" pull -q --ff-only; else git clone -q --depth 1 "$from" "$to"; fi

  domain=${1:-}
  if [ -z "$domain" ] && [ ! -f "$to/infrastructure/dedicated/.env" ]; then
    number=$(curl -4fsS -m 20 https://checkip.amazonaws.com)
    # A free service: any name that ends like this leads to the number in it.
    domain=trial-${number//./-}.sslip.io
  fi
  exec "$to/infrastructure/trial/setup.sh" "$domain"
}
main "$@" < /dev/null
