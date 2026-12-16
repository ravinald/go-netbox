#!/usr/bin/env bash
#
# Prints the next release tag for the NetBox version in api/netbox_version.
# NetBox X.Y.P maps to vX.Y.(P*100 + revision): v4.7.700 is the first release
# generated from NetBox 4.7.7, v4.7.701 the next client fix on that schema.
# Go reads anything after a hyphen as a pre-release that sorts below the
# release, so the revision has to live in the patch number.
#
# Exits 3 when HEAD already carries the newest tag for this NetBox version.

set -euo pipefail

version="$(cat api/netbox_version)"
if ! [[ "${version}" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)$ ]]; then
  echo "api/netbox_version is not a release version: ${version}" >&2
  exit 1
fi
major="${BASH_REMATCH[1]}"
minor="${BASH_REMATCH[2]}"
base=$((BASH_REMATCH[3] * 100))

latest=-1
while read -r tag; do
  [[ "${tag}" =~ ^v${major}\.${minor}\.([0-9]+)$ ]] || continue
  patch="${BASH_REMATCH[1]}"
  if ((patch >= base && patch < base + 100 && patch > latest)); then
    latest="${patch}"
  fi
done < <(git tag --list "v${major}.${minor}.*")

if ((latest < 0)); then
  echo "v${major}.${minor}.${base}"
  exit 0
fi
if [ "$(git rev-parse "v${major}.${minor}.${latest}^{commit}")" = "$(git rev-parse HEAD)" ]; then
  echo "HEAD is already v${major}.${minor}.${latest}" >&2
  exit 3
fi
if ((latest == base + 99)); then
  echo "v${major}.${minor}.${latest} is the last revision this NetBox version can carry" >&2
  exit 1
fi
echo "v${major}.${minor}.$((latest + 1))"
