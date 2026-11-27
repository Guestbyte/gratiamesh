#!/usr/bin/env bash
# Decide the next semver from Conventional Commits since the last vX.Y.Z tag.
#
#   feat:            minor  (evolutivo)
#   fix:             patch
#   type!: or BREAKING CHANGE:  major
#   anything else:   no release
#
# Subcommands:
#   plan                 print shell assignments: current, bump, version, release, previous_tag
#   notes VERSION DATE   markdown section for CHANGELOG.md
#   apply VERSION        write VERSION and insert the changelog section
set -euo pipefail

rank_of() {
  case "$1" in
    major) echo 3 ;;
    minor) echo 2 ;;
    patch) echo 1 ;;
    *) echo 0 ;;
  esac
}

bump_of_message() {
  local msg="$1" subject
  local re_major='^[a-zA-Z]+(\([^)]+\))?!:'
  local re_feat='^feat(\([^)]+\))?:'
  local re_fix='^fix(\([^)]+\))?:'
  subject="${msg%%$'\n'*}"
  subject="${subject//$'\r'/}"
  if [[ "${msg}" == *"BREAKING CHANGE"* ]]; then
    echo major
    return
  fi
  if [[ "${subject}" =~ ${re_major} ]]; then
    echo major
    return
  fi
  if [[ "${subject}" =~ ${re_feat} ]]; then
    echo minor
    return
  fi
  if [[ "${subject}" =~ ${re_fix} ]]; then
    echo patch
    return
  fi
  echo none
}

highest_bump() {
  local best="none" best_rank=0 msg="" line b r
  while IFS= read -r line || [[ -n "${line}" ]]; do
    if [[ "${line}" == "@@END@@" ]]; then
      b=$(bump_of_message "${msg}")
      r=$(rank_of "${b}")
      if (( r > best_rank )); then
        best="${b}"
        best_rank="${r}"
      fi
      msg=""
      continue
    fi
    msg+="${line}"$'\n'
  done
  if [[ -n "${msg//[$'\n\r ']/}" ]]; then
    b=$(bump_of_message "${msg}")
    r=$(rank_of "${b}")
    if (( r > best_rank )); then
      best="${b}"
    fi
  fi
  printf '%s\n' "${best}"
}

next_version() {
  local current="$1" bump="$2" major minor patch next
  if [[ ! "${current}" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)$ ]]; then
    echo "next-semver: current version is not X.Y.Z: ${current}" >&2
    return 1
  fi
  major="${BASH_REMATCH[1]}"
  minor="${BASH_REMATCH[2]}"
  patch="${BASH_REMATCH[3]}"
  case "${bump}" in
    major) next="$((major + 1)).0.0" ;;
    minor) next="${major}.$((minor + 1)).0" ;;
    patch) next="${major}.${minor}.$((patch + 1))" ;;
    *) next="${current}" ;;
  esac
  # Hard gate: never auto-promote 0.x → 1.0.0 without maintainer override.
  if [[ "${bump}" == "major" && "${major}" -eq 0 && "${FORCE_V1:-}" != "1" ]]; then
    echo "next-semver: refusing ${current} → ${next} (v1 requires explicit permission; set FORCE_V1=1)" >&2
    return 1
  fi
  echo "${next}"
}

repo_root() {
  git rev-parse --show-toplevel
}

current_version_file() {
  local root version
  root=$(repo_root)
  if [[ -f "${root}/VERSION" ]]; then
    version=$(tr -d '[:space:]' < "${root}/VERSION")
  else
    version="0.0.0"
  fi
  printf '%s\n' "${version}"
}

previous_tag() {
  local tag
  local -a tags=()
  while IFS= read -r tag; do
    tags+=("${tag}")
  done < <(git tag --list 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname)
  for tag in "${tags[@]}"; do
    if [[ "${tag}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
      printf '%s\n' "${tag}"
      return 0
    fi
  done
}

commit_log() {
  local tag="$1"
  if [[ -z "${tag}" ]]; then
    return 0
  fi
  git log "${tag}..HEAD" --format='%s%n%b%n@@END@@'
}

cmd_plan() {
  local tag current bump version release
  tag=$(previous_tag || true)
  if [[ -z "${tag}" ]]; then
    current=$(current_version_file)
    bump="none"
    version="${current}"
    release="true"
  else
    current="${tag#v}"
    bump=$(commit_log "${tag}" | highest_bump)
    version=$(next_version "${current}" "${bump}")
    if [[ "${bump}" == "none" ]]; then
      release="false"
    else
      release="true"
    fi
  fi
  printf 'current=%q\n' "${current}"
  printf 'bump=%q\n' "${bump}"
  printf 'version=%q\n' "${version}"
  printf 'release=%q\n' "${release}"
  printf 'previous_tag=%q\n' "${tag}"
}

heading_for() {
  case "$1" in
    major) echo "Breaking" ;;
    minor) echo "Features" ;;
    patch) echo "Fixes" ;;
    *) echo "" ;;
  esac
}

cmd_notes() {
  local version="$1" date="$2" tag subject b
  tag=$(previous_tag || true)
  printf '## [%s] - %s\n\n' "${version}" "${date}"
  if [[ -z "${tag}" ]]; then
    printf -- '- First published image for this version.\n\n'
    return 0
  fi
  local -a breaking=() features=() fixes=()
  local msg="" line
  while IFS= read -r line || [[ -n "${line}" ]]; do
    if [[ "${line}" != "@@END@@" ]]; then
      msg+="${line}"$'\n'
      continue
    fi
    b=$(bump_of_message "${msg}")
    subject="${msg%%$'\n'*}"
    subject="${subject//$'\r'/}"
    case "${b}" in
      major) breaking+=("- ${subject}") ;;
      minor) features+=("- ${subject}") ;;
      patch) fixes+=("- ${subject}") ;;
    esac
    msg=""
  done < <(commit_log "${tag}")
  if (( ${#breaking[@]} )); then
    printf '### Breaking\n\n'
    printf '%s\n' "${breaking[@]}"
    printf '\n'
  fi
  if (( ${#features[@]} )); then
    printf '### Features\n\n'
    printf '%s\n' "${features[@]}"
    printf '\n'
  fi
  if (( ${#fixes[@]} )); then
    printf '### Fixes\n\n'
    printf '%s\n' "${fixes[@]}"
    printf '\n'
  fi
}

cmd_apply() {
  local version="$1" root date
  root=$(repo_root)
  date=$(date -u +%Y-%m-%d)
  printf '%s\n' "${version}" > "${root}/VERSION"
  local notes
  notes=$(mktemp)
  cmd_notes "${version}" "${date}" > "${notes}"
  python3 - "${root}/CHANGELOG.md" "${version}" "${notes}" << 'PY'
import pathlib, sys
path, version, notes = sys.argv[1:]
section = pathlib.Path(notes).read_text()
if not section.endswith("\n"):
    section += "\n"
file = pathlib.Path(path)
text = file.read_text() if file.exists() else ""
heading = f"## [{version}]"
if heading in text:
    raise SystemExit(0)
marker = "## [Unreleased]"
if marker in text:
    text = text.replace(marker, section + marker, 1)
else:
    text = section + text
file.write_text(text)
PY
  rm -f "${notes}"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  cmd="${1:-plan}"
  case "${cmd}" in
    plan) cmd_plan ;;
    notes)
      cmd_notes "${2:?version}" "${3:?date}"
      ;;
    apply)
      cmd_apply "${2:?version}"
      ;;
    *)
      echo "usage: $0 plan|notes VERSION DATE|apply VERSION" >&2
      exit 2
      ;;
  esac
fi
