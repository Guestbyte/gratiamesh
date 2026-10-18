#!/usr/bin/env bash
# Idempotent: generate AI_MEMORY_ROOT_TOKEN + AI_MEMORY_TOKEN_PEPPER in deploy/bare/.env
# if they are missing. Losing the pepper invalidates all ai-memory API keys.
set -euo pipefail
BARE="$(cd "$(dirname "$0")/.." && pwd)"
ENV="${BARE}/.env"
python3 "${BARE}/scripts/prepare_env.py"

put() {
  python3 - "$ENV" "$1" "$2" <<'PY'
import os, sys, tempfile
path, key, value = sys.argv[1], sys.argv[2], sys.argv[3]
prefix = f"{key}="
text = ""
if os.path.isfile(path):
    text = open(path, encoding="utf-8").read()
lines = text.splitlines()
out, replaced = [], False
for line in lines:
    if line.startswith(prefix):
        if not replaced:
            out.append(f"{key}={value}")
            replaced = True
        continue
    out.append(line)
if not replaced:
    out.append(f"{key}={value}")
fd, tmp = tempfile.mkstemp(prefix=".env.", dir=os.path.dirname(path) or ".")
try:
    os.fchmod(fd, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        f.write("\n".join(out) + "\n")
        f.flush()
        os.fsync(f.fileno())
    os.replace(tmp, path)
    os.chmod(path, 0o600)
except BaseException:
    try:
        os.unlink(tmp)
    except FileNotFoundError:
        pass
    raise
print(f"[memory-secrets] wrote {key} (value withheld)")
PY
}

read_key() {
  python3 - "$ENV" "$1" <<'PY'
import os, sys
path, key = sys.argv[1], sys.argv[2]
prefix = f"{key}="
if not os.path.isfile(path):
    raise SystemExit
for line in open(path, encoding="utf-8"):
    if line.startswith(prefix):
        print(line[len(prefix):].strip().strip("\"'"))
PY
}

token="$(read_key AI_MEMORY_ROOT_TOKEN || true)"
pepper="$(read_key AI_MEMORY_TOKEN_PEPPER || true)"

if [[ -z "${token}" ]]; then
  if docker image inspect akitaonrails/ai-memory:2.6.0 >/dev/null 2>&1; then
    token="$(docker run --rm --entrypoint /usr/local/bin/ai-memory akitaonrails/ai-memory:2.6.0 generate-auth-token 2>/dev/null | tr -d '\r' | tail -1)"
  fi
  if [[ -z "${token}" ]]; then
    token="aim_$(openssl rand -hex 24)"
    echo "[memory-secrets] generated fallback root token (image not pulled yet)"
  fi
  put AI_MEMORY_ROOT_TOKEN "${token}"
else
  echo "[memory-secrets] AI_MEMORY_ROOT_TOKEN already set"
fi

if [[ -z "${pepper}" ]]; then
  put AI_MEMORY_TOKEN_PEPPER "$(openssl rand -hex 32)"
else
  echo "[memory-secrets] AI_MEMORY_TOKEN_PEPPER already set"
fi

prov="$(read_key AI_MEMORY_EMBEDDING_PROVIDER || true)"
if [[ -z "${prov}" ]]; then
  put AI_MEMORY_EMBEDDING_PROVIDER none
fi
url="$(read_key GRATIA_AI_MEMORY_URL || true)"
if [[ -z "${url}" ]]; then
  put GRATIA_AI_MEMORY_URL "http://127.0.0.1:49374"
fi
echo "[memory-secrets] ready"
