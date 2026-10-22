#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck disable=SC1091
source "${root}/scripts/delete-hub-sha-tags.sh"

fail() { echo "FAIL: $*" >&2; exit 1; }

is_sha_tag "worker-ab84306ea98526dd1dbe43fb70b719e28770862c" || fail "full worker sha"
is_sha_tag "api-e9db95174b3d4e67dbffb648d5c211d74f7f0639" || fail "full api sha"
is_sha_tag "worker-0.2.0" && fail "semver must stay"
is_sha_tag "api-0.2.0" && fail "api semver must stay"
is_sha_tag "worker" && fail "channel must stay"
is_sha_tag "api" && fail "api channel must stay"
is_sha_tag "worker-amd64" && fail "arch piece must stay"
is_sha_tag "worker-arm64" && fail "arch piece must stay"
is_sha_tag "api-amd64" && fail "stale arch tag is not a commit sha"
is_sha_tag "worker-ab84306" && fail "short sha must stay unmatched"

echo "sha tag filter ok"
