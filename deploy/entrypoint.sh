#!/bin/sh
set -e

PUID="${PUID:-1026}"
PGID="${PGID:-100}"
UMASK="${UMASK:-002}"

umask "$UMASK"

mkdir -p "${REPO_ROOT:-/data/repository}" \
         "${RELEASES_DIR:-/data/releases}" \
         "${CUSTOM_DIR:-/data/custom}"

# Ensure internal app directories are writable by PUID:PGID without recursively chowning large NAS shares
chown "${PUID}:${PGID}" "${RELEASES_DIR:-/data/releases}" "${CUSTOM_DIR:-/data/custom}" 2>/dev/null || true

if [ "$(id -u)" = "0" ]; then
    exec su-exec "${PUID}:${PGID}" /usr/local/bin/lan-file-manager "$@"
else
    exec /usr/local/bin/lan-file-manager "$@"
fi
