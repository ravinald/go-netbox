#!/usr/bin/env bash

set -euo pipefail

MAX_LINES="${MAX_LINES:-200}"
base="${1:-$(git tag --list 'v*' --sort=-v:refname | head -1)}"

if [ -z "${base}" ]; then
  echo "No earlier tag to compare the API against."
  exit 0
fi

module="$(go list -m)"
work="$(mktemp -d)"
cleanup() {
  git worktree remove --force "${work}/old" 2> /dev/null || true
  rm -rf "${work}"
}
trap cleanup EXIT

git worktree add --quiet --detach "${work}/old" "${base}"
(cd "${work}/old" && apidiff -w "${work}/old.export" "${module}")
apidiff -w "${work}/new.export" "${module}"
apidiff "${work}/old.export" "${work}/new.export" > "${work}/diff.txt"

removed="$(awk '/^Incompatible/{s=1; next} /^Compatible/{s=0} s && /^- /' "${work}/diff.txt" | wc -l | tr -d ' ')"
added="$(awk '/^Compatible/{s=1; next} /^Incompatible/{s=0} s && /^- /' "${work}/diff.txt" | wc -l | tr -d ' ')"

echo "### Go API changes since ${base}"
echo
if [ "${removed}" -eq 0 ] && [ "${added}" -eq 0 ]; then
  echo "None."
  exit 0
fi
echo "${removed} incompatible, ${added} compatible."
if [ "${removed}" -gt 0 ]; then
  echo "Callers using an incompatible identifier need a code change to move to this version."
fi
echo
echo '```'
head -n "${MAX_LINES}" "${work}/diff.txt"
echo '```'
total="$(wc -l < "${work}/diff.txt" | tr -d ' ')"
if [ "${total}" -gt "${MAX_LINES}" ]; then
  echo
  # A pull request body holds 65,536 characters; a schema-wide rename lists thousands of lines.
  echo "$((total - MAX_LINES)) more lines are in the log of the workflow run that produced this."
  cat "${work}/diff.txt" >&2
fi
