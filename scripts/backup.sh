#!/usr/bin/env bash
# Logical backup of every TRYST database (D-57). Production also runs the managed
# database's point-in-time recovery; this is the portable, encrypted copy and the input to
# the restore drill (scripts/restore-drill.sh, docs/runbooks/restore.md).
#
#   BACKUP_DIR=/backups DATABASE_URL_IDENTITY=... (all six) scripts/backup.sh
#
# Optional:
#   BACKUP_KEY_FILE   passphrase file; every dump is streamed straight into an encrypted
#                     file (AES-256, PBKDF2), so no plaintext copy is ever written
#   KEYS_BACKUP_DIR   separate destination for the key database, which has its own,
#                     shorter retention (7 days) so crypto-erasure reaches backups quickly
# The erasure ledger is backed up too, but restores always use the live ledger.
set -euo pipefail
stamp=$(date -u +%Y%m%dT%H%M%SZ)
out="${BACKUP_DIR:?BACKUP_DIR is required}/$stamp"
keys_out="${KEYS_BACKUP_DIR:-$BACKUP_DIR}/$stamp"
mkdir -p "$out" "$keys_out"
dbs="IDENTITY PROFILE KEYS SAFETY COMMERCE LEDGER"
[ -n "${DATABASE_URL_GROWTH:-}" ] && dbs="$dbs GROWTH" # growth intelligence (D-73), when present
for db in $dbs; do
  var="DATABASE_URL_$db"
  dsn="${!var:?$var is required}"
  name=$(echo "$db" | tr '[:upper:]' '[:lower:]')
  dir="$out"; [ "$db" = KEYS ] && dir="$keys_out"
  if [ -n "${BACKUP_KEY_FILE:-}" ]; then
    # Streamed straight into the cipher: no plaintext dump ever touches the disk (D-76).
    pg_dump --format=custom --no-owner --no-privileges --dbname="$dsn" |
      openssl enc -aes-256-cbc -pbkdf2 -iter 200000 -salt -pass "file:$BACKUP_KEY_FILE" -out "$dir/$name.dump.enc"
  else
    pg_dump --format=custom --no-owner --no-privileges --dbname="$dsn" --file="$dir/$name.dump"
  fi
done
( cd "$out" && sha256sum ./* > MANIFEST.sha256 )
[ "$keys_out" != "$out" ] && ( cd "$keys_out" && sha256sum ./* > MANIFEST.sha256 )
echo "$out"
