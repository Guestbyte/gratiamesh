#!/usr/bin/env bash
# Exercises scripts/next-semver.sh without touching the real repository tags.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck disable=SC1091
source "${root}/scripts/next-semver.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

assert_eq() {
  local got="$1" want="$2" label="$3"
  if [[ "${got}" != "${want}" ]]; then
    fail "${label}: got ${got}, want ${want}"
  fi
}

assert_eq "$(bump_of_message "fix: patch a leak")" "patch" "fix subject"
assert_eq "$(bump_of_message "feat(ui): show version")" "minor" "feat subject"
assert_eq "$(bump_of_message "feat!: drop v1")" "major" "bang subject"
assert_eq "$(bump_of_message $'fix: small\n\nBREAKING CHANGE: wire format')" "major" "breaking footer"
assert_eq "$(bump_of_message "docs: readme")" "none" "docs subject"
assert_eq "$(bump_of_message "chore(release): 0.2.1 [skip ci]")" "none" "release chore"
assert_eq "$(bump_of_message "refactor: rename")" "none" "refactor"

assert_eq "$(printf '%s\n' 'feat: a' '' '@@END@@' 'fix: b' '' '@@END@@' | highest_bump)" "minor" "feat beats fix"
assert_eq "$(printf '%s\n' 'fix: a' '' '@@END@@' 'docs: b' '' '@@END@@' | highest_bump)" "patch" "fix beats docs"
assert_eq "$(printf '%s\n' 'docs: a' '' '@@END@@' | highest_bump)" "none" "docs only"
assert_eq "$(printf '%s\n' 'feat!: a' '' '@@END@@' 'feat: b' '' '@@END@@' | highest_bump)" "major" "breaking beats feat"

assert_eq "$(next_version 0.2.0 patch)" "0.2.1" "patch bump"
assert_eq "$(next_version 0.2.0 minor)" "0.3.0" "minor bump"
assert_eq "$(next_version 0.9.1 major)" "1.0.0" "major bump"
assert_eq "$(next_version 1.2.3 none)" "1.2.3" "no bump"

work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT
git -C "${work}" init -q
git -C "${work}" config user.email "semver-test@example.com"
git -C "${work}" config user.name "semver-test"
git -C "${work}" config commit.gpgsign false
printf '0.2.0\n' > "${work}/VERSION"
printf '## [Unreleased]\n\n- kept\n' > "${work}/CHANGELOG.md"
git -C "${work}" add VERSION CHANGELOG.md
git -C "${work}" commit -q -m "chore: init"

plan_in() {
  git -C "${work}" -c safe.directory="${work}" rev-parse --show-toplevel >/dev/null
  (
    cd "${work}"
    cmd_plan
  )
}

eval "$(plan_in)"
assert_eq "${release}" "true" "first stamp releases"
assert_eq "${version}" "0.2.0" "first stamp keeps VERSION"
assert_eq "${bump}" "none" "first stamp does not scan history"
assert_eq "${previous_tag}" "" "first stamp has no tag"

git -C "${work}" tag v0.2.0-rc1
git -C "${work}" tag v0.9.0
git -C "${work}" tag v0.10.0
git -C "${work}" commit -q --allow-empty -m "docs: note"
eval "$(plan_in)"
assert_eq "${previous_tag}" "v0.10.0" "highest final tag, rc ignored"
assert_eq "${release}" "false" "docs does not release"
assert_eq "${version}" "0.10.0" "version stays on the tag"

git -C "${work}" commit -q --allow-empty -m "fix: close the session"
git -C "${work}" commit -q --allow-empty -m "feat: header version"
eval "$(plan_in)"
assert_eq "${bump}" "minor" "feat wins over fix"
assert_eq "${version}" "0.11.0" "minor from 0.10.0"
assert_eq "${release}" "true" "feat releases"

notes=$(cd "${work}" && cmd_notes 0.11.0 2026-10-22)
printf '%s\n' "${notes}" > "${work}/notes.md"
grep -q '## \[0.11.0\] - 2026-10-22' "${work}/notes.md" || fail "notes heading"
grep -q 'feat: header version' "${work}/notes.md" || fail "notes feature"
grep -q 'fix: close the session' "${work}/notes.md" || fail "notes fix"

(cd "${work}" && cmd_apply 0.11.0)
assert_eq "$(tr -d '[:space:]' < "${work}/VERSION")" "0.11.0" "apply writes VERSION"
grep -q '## \[0.11.0\]' "${work}/CHANGELOG.md" || fail "changelog section"
grep -q '## \[Unreleased\]' "${work}/CHANGELOG.md" || fail "unreleased kept"
grep -q -- '- kept' "${work}/CHANGELOG.md" || fail "curated bullet kept"
(cd "${work}" && cmd_apply 0.11.0)
count=$(grep -c '## \[0.11.0\]' "${work}/CHANGELOG.md")
assert_eq "${count}" "1" "apply is idempotent"

git -C "${work}" tag -d v0.10.0 v0.9.0 v0.2.0-rc1 >/dev/null
git -C "${work}" tag v0.11.0
git -C "${work}" commit -q --allow-empty -m "fix!: remove the old route"
eval "$(plan_in)"
assert_eq "${bump}" "major" "bang fix is major"
assert_eq "${version}" "1.0.0" "major resets minor and patch"

echo "next-semver tests ok"
