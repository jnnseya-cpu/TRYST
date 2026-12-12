#!/usr/bin/env bash
# Writes /run/tryst/api.env, safety.env and growth.env from Google Secret Manager at boot.
# /run is tmpfs: secrets never touch the VM's disk. The VM's service account needs
# roles/secretmanager.secretAccessor on these secrets only.
#
#   ENV=prod deploy/gcp/fetch-secrets.sh
set -euo pipefail
env_name="${ENV:?set ENV (prod or staging)}"
project="${PROJECT:-$(gcloud config get-value project 2>/dev/null)}"
dir=/run/tryst
install -d -m 0700 "$dir"

# Names as in deploy/gcp/terraform/secrets.tf. API_CONFIG (setup.sh's non-secret settings)
# comes first so that a vendor setting a lead entered in the staff console, read after it,
# is the one that counts.
api=(API_CONFIG DATA_KEK DSR_SIGNING_KEY CONTACT_PEPPER ANCHOR_PEPPER VAPID_PRIVATE_KEY POSTMARK_SERVER_TOKEN
  TWILIO_AUTH_TOKEN DATABASE_URL_IDENTITY DATABASE_URL_PROFILE DATABASE_URL_KEYS
  DATABASE_URL_COMMERCE DATABASE_URL_LEDGER INTERNAL_SECRET_SAFETY INTERNAL_SECRET_PLATFORM
  INTERNAL_SECRET_SAFETY_PREVIOUS INTERNAL_SECRET_PLATFORM_PREVIOUS
  INTERNAL_SECRET_GROWTH INTERNAL_SECRET_GROWTH_PREVIOUS
  # Vendor settings (backend/internal/vendorkeys; the staff console's "Vendor keys" page)
  SMTP_HOST SMTP_PORT SMTP_USER SMTP_PASSWORD OTP_EMAIL_FROM
  ASSURANCE_URL ASSURANCE_PROVIDER ASSURANCE_CERTS ASSURANCE_API_KEY ASSURANCE_SECRET ASSURANCE_CALLBACK_SECRET
  LIVENESS_URL LIVENESS_API_KEY LIVENESS_SECRET ARC_URL ARC_API_KEY ARC_SECRET
  STRIPE_SECRET_KEY STRIPE_WEBHOOK_SECRET STRIPE_PRICE_TRYST_PLUS STRIPE_PRICE_TRYST_PLUS_ANNUAL
  SIGHTENGINE_USER SIGHTENGINE_SECRET PHOTODNA_KEY
  # Staff sign-in for voucher issuing (D-76: without these every voucher request was 401)
  STAFF_ROSTER SAFETY_CONFIG )
safety=(DATABASE_URL_SAFETY DATABASE_URL_LEDGER INTERNAL_SECRET_SAFETY INTERNAL_SECRET_PLATFORM
  INTERNAL_SECRET_SAFETY_PREVIOUS INTERNAL_SECRET_PLATFORM_PREVIOUS STAFF_ROSTER SAFETY_CONFIG)
# Growth intelligence (D-73): its own database and internal secret, the console's staff
# sign-in (SAFETY_CONFIG) and roster; no credential to any member database.
growth=(DATABASE_URL_GROWTH INTERNAL_SECRET_GROWTH INTERNAL_SECRET_GROWTH_PREVIOUS STAFF_ROSTER SAFETY_CONFIG GROWTH_CONFIG)

write() { # file, names...
  local out="$1"; shift
  local tmp; tmp="$(mktemp -p "$dir")"
  chmod 0600 "$tmp"
  for n in "$@"; do
    if ! v="$(gcloud secrets versions access latest --secret="tryst-$env_name-$n" --project="$project" 2>/dev/null)"; then
      continue # optional secrets (an API key a vendor doesn't issue, a *_PREVIOUS outside a rotation)
    fi
    case "$n" in
      API_CONFIG|SAFETY_CONFIG|GROWTH_CONFIG) printf '%s\n' "$v" >>"$tmp" ;; # KEY=value lines of non-secret settings
      *) printf '%s=%s\n' "$n" "$(printf '%s' "$v" | tr -d '\n')" >>"$tmp" ;;
    esac
  done
  mv "$tmp" "$dir/$out"
}
write api.env "${api[@]}"
write safety.env "${safety[@]}"
write growth.env "${growth[@]}"
echo "secrets written to $dir (tmpfs)"
