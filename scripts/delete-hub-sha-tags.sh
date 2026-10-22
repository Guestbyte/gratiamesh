#!/usr/bin/env bash
# Remove Docker Hub tags named api-<40 hex> or worker-<40 hex>.
# Semver tags (api-0.2.0), the moving channels (api, worker) and the
# single-arch pieces (worker-amd64, worker-arm64) stay.
set -euo pipefail

is_sha_tag() {
  [[ "$1" =~ ^(api|worker)-[0-9a-f]{40}$ ]]
}

if [[ "${BASH_SOURCE[0]}" != "$0" ]]; then
  return 0
fi

: "${DOCKERHUB_USERNAME:?DOCKERHUB_USERNAME is required}"
: "${DOCKERHUB_TOKEN:?DOCKERHUB_TOKEN is required}"

exec python3 - "${DOCKERHUB_REPO:-guestbyte/gratiamesh}" << 'PY'
import json, os, re, sys, urllib.error, urllib.request

repo = sys.argv[1]
sha_tag = re.compile(r"^(api|worker)-[0-9a-f]{40}$")
username = os.environ["DOCKERHUB_USERNAME"]
password = os.environ["DOCKERHUB_TOKEN"]

def request(url, method="GET", body=None, token=None):
    data = None if body is None else json.dumps(body).encode()
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"JWT {token}"
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=60) as resp:
            raw = resp.read()
            return resp.status, raw
    except urllib.error.HTTPError as err:
        return err.code, err.read()

status, raw = request(
    "https://hub.docker.com/v2/users/login/",
    method="POST",
    body={"username": username, "password": password},
)
if status != 200:
    sys.stderr.write(f"docker hub login failed: HTTP {status}\n")
    sys.exit(1)
token = json.loads(raw)["token"]

page = f"https://hub.docker.com/v2/repositories/{repo}/tags?page_size=100"
names = []
while page:
    status, raw = request(page, token=token)
    if status != 200:
        sys.stderr.write(f"list tags failed: HTTP {status}\n")
        sys.exit(1)
    payload = json.loads(raw)
    names.extend(item["name"] for item in payload.get("results", []))
    page = payload.get("next") or ""

deleted = 0
for name in names:
    if not sha_tag.fullmatch(name):
        continue
    url = f"https://hub.docker.com/v2/repositories/{repo}/tags/{name}/"
    status, raw = request(url, method="DELETE", token=token)
    if status not in (200, 202, 204, 404):
        sys.stderr.write(f"failed to delete {name}: HTTP {status}\n")
        sys.exit(1)
    print(f"deleted {name}")
    deleted += 1
print(f"deleted {deleted} sha tags")
PY
