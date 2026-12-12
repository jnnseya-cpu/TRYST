#!/usr/bin/env bash
# Weekly: encrypted logical backups of every database (scripts/backup.sh). The main and
# ledger dumps are copied to the Hostinger VPS (OFFSITE_TARGET, e.g.
# backup@vps.example:/srv/tryst-backups) with the key in OFFSITE_SSH_KEY. The keys database
# dump stays on Google Cloud and is deleted after 7 days: its short life is what makes a
# member's deletion permanent. Cloud SQL's own backups stay the primary restore path.
# Does nothing until OFFSITE_TARGET is set.
set -euo pipefail
env_name="${ENV:?}"
secret() { gcloud secrets versions access latest --secret="tryst-$env_name-$1" 2>/dev/null; }
target="$(secret OFFSITE_TARGET || true)"
if [ -z "$target" ]; then echo "off-site backup not configured (OFFSITE_TARGET)"; exit 0; fi
umask 077
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
secret BACKUP_KEY >"$work/key"
secret OFFSITE_SSH_KEY >"$work/ssh"
# Read only the database addresses, as data (D-76). Never source these files: they hold
# values staff can set in the console, and sourcing would run them as root.
dsn() { # name, file: the value after NAME= on its line, verbatim
  local line; line="$(grep -m1 "^$1=" "$2" || true)"; printf '%s' "${line#*=}"
}
export DATABASE_URL_IDENTITY DATABASE_URL_PROFILE DATABASE_URL_KEYS DATABASE_URL_COMMERCE DATABASE_URL_LEDGER DATABASE_URL_SAFETY
DATABASE_URL_IDENTITY="$(dsn DATABASE_URL_IDENTITY /run/tryst/api.env)"
DATABASE_URL_PROFILE="$(dsn DATABASE_URL_PROFILE /run/tryst/api.env)"
DATABASE_URL_KEYS="$(dsn DATABASE_URL_KEYS /run/tryst/api.env)"
DATABASE_URL_COMMERCE="$(dsn DATABASE_URL_COMMERCE /run/tryst/api.env)"
DATABASE_URL_LEDGER="$(dsn DATABASE_URL_LEDGER /run/tryst/api.env)"
DATABASE_URL_SAFETY="$(dsn DATABASE_URL_SAFETY /run/tryst/safety.env)"
if [ -f /run/tryst/growth.env ]; then
  DATABASE_URL_GROWTH="$(dsn DATABASE_URL_GROWTH /run/tryst/growth.env)"; export DATABASE_URL_GROWTH
fi
# Keep at most one key-database dump: this week's replaces last week's before it is made, so
# none is ever older than the weekly timer's 7 days.
find /var/backups/tryst-keys -mindepth 1 -maxdepth 1 -exec rm -rf {} + 2>/dev/null || true
out="$(BACKUP_DIR=/var/backups/tryst KEYS_BACKUP_DIR=/var/backups/tryst-keys BACKUP_KEY_FILE="$work/key" \
  /opt/tryst/scripts/backup.sh)"
rsync -a -e "ssh -i $work/ssh -o StrictHostKeyChecking=accept-new -o BatchMode=yes" "$out" "$target/"
find /var/backups/tryst -mindepth 1 -maxdepth 1 -mtime +7 -exec rm -rf {} +
echo "off-site copy done: $(basename "$out")"
