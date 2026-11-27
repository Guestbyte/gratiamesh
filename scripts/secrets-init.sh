#!/usr/bin/env bash
# Initialize local secret files (DB passwords, data key, Vault KEK). Idempotent.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SECRETS="$ROOT/.secrets"
mkdir -p "$SECRETS/vault_kek"
umask 077

copy_example() {
  local name="$1"
  if [[ ! -f "$SECRETS/$name" && -f "$SECRETS/$name.example" ]]; then
    cp "$SECRETS/$name.example" "$SECRETS/$name"
    chmod 600 "$SECRETS/$name"
    echo "[secrets-init] created $name from example"
  fi
}

copy_example db_password.txt
copy_example bifrost_db_password.txt

if [[ ! -f "$SECRETS/data_key.txt" ]]; then
  openssl rand -base64 32 | tr -d '\n' >"$SECRETS/data_key.txt"
  chmod 600 "$SECRETS/data_key.txt"
  echo "[secrets-init] created data_key.txt"
fi

KEK_ID="${GRATIA_VAULT_KEK_CURRENT_ID:-local-v1}"
if [[ ! -f "$SECRETS/vault_kek/$KEK_ID" ]]; then
  # RawURLEncoding 32-byte key for Go CDK localsecrets
  openssl rand 32 | python3 -c 'import sys,base64; sys.stdout.write(base64.urlsafe_b64encode(sys.stdin.buffer.read()).decode().rstrip("="))' >"$SECRETS/vault_kek/$KEK_ID"
  chmod 400 "$SECRETS/vault_kek/$KEK_ID"
  echo "[secrets-init] created vault_kek/$KEK_ID"
fi

# Helpful env snippet (not sourced automatically).
cat >"$SECRETS/vault.env.example" <<EOF
# Copy values into deploy/bare/.env or compose env:
export GRATIA_DATA_KEY="\$(cat $SECRETS/data_key.txt)"
export GRATIA_VAULT_KEK_DIR="$SECRETS/vault_kek"
export GRATIA_VAULT_KEK_CURRENT_ID="$KEK_ID"
EOF

echo "[secrets-init] ready (data key + vault KEK are independent)"
