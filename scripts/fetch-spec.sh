#!/usr/bin/env bash

set -euo pipefail

NETBOX_VERSION="$1"
NETBOX_DOCKER_VERSION="$2"

REPO_DIR="${PWD}/.netbox-docker"

rm -rf "${REPO_DIR}"

git clone https://github.com/netbox-community/netbox-docker.git \
  --config advice.detachedHead=false \
  --branch ${NETBOX_DOCKER_VERSION} \
  --depth=1 \
  --quiet \
  "${REPO_DIR}"

mv "${REPO_DIR}/docker-compose.override.yml.example" "${REPO_DIR}/docker-compose.override.yml"

export VERSION="v${NETBOX_VERSION}"
docker compose --project-directory="${REPO_DIR}" up --detach --quiet-pull netbox

for _ in $(seq 1 600); do
  if curl --silent --fail --output api/openapi.yaml http://localhost:8000/api/schema/; then
    break
  fi
  sleep 1
done

if ! head -1 api/openapi.yaml | grep -q '^openapi:'; then
  echo "fetch-spec: no OpenAPI document from NetBox ${NETBOX_VERSION} after 600 s" >&2
  docker compose --project-directory="${REPO_DIR}" logs netbox | tail -50 >&2
  docker compose --project-directory="${REPO_DIR}" down --volumes
  exit 1
fi

docker compose --project-directory="${REPO_DIR}" down --volumes

rm -rf "${REPO_DIR}"
