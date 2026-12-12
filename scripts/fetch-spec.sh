#!/usr/bin/env bash

set -euo pipefail

NETBOX_VERSION="$1"
NETBOX_DOCKER_VERSION="$2"

REPO_DIR="${PWD}/.netbox-docker"
COMPOSE=(docker compose --project-directory="${REPO_DIR}")

# A throwaway superuser for the live tests. Its name must differ from any user in
# loaded sample data: netbox-docker skips creating the user, and its token, when the
# name already exists. A v2 key is exactly 12 characters.
SUPERUSER_API_KEY="gonetboxtest"
SUPERUSER_API_TOKEN="0123456789abcdef0123456789abcdef01234567"

if [ -d "${REPO_DIR}" ]; then
  "${COMPOSE[@]}" down --volumes 2> /dev/null || true
fi
rm -rf "${REPO_DIR}"

git clone https://github.com/netbox-community/netbox-docker.git \
  --config advice.detachedHead=false \
  --branch "${NETBOX_DOCKER_VERSION}" \
  --depth=1 \
  --quiet \
  "${REPO_DIR}"

cat > "${REPO_DIR}/docker-compose.override.yml" <<EOF
services:
  netbox:
    ports:
      - "8000:8080"
    environment:
      SKIP_SUPERUSER: "false"
      SUPERUSER_NAME: "gonetbox"
      SUPERUSER_EMAIL: "gonetbox@example.com"
      SUPERUSER_PASSWORD: "gonetbox-test-only"
      SUPERUSER_API_KEY: "${SUPERUSER_API_KEY}"
      SUPERUSER_API_TOKEN: "${SUPERUSER_API_TOKEN}"
EOF

export VERSION="v${NETBOX_VERSION}"
"${COMPOSE[@]}" up --detach --quiet-pull netbox

for _ in $(seq 1 600); do
  if curl --silent --fail --output api/openapi.yaml http://localhost:8000/api/schema/; then
    break
  fi
  sleep 1
done

if [[ "$(head -1 api/openapi.yaml 2> /dev/null)" != openapi:* ]]; then
  echo "fetch-spec: no OpenAPI document from NetBox ${NETBOX_VERSION} after 600 s" >&2
  "${COMPOSE[@]}" logs netbox | tail -50 >&2
  "${COMPOSE[@]}" down --volumes
  exit 1
fi

if [ -n "${KEEP_NETBOX:-}" ]; then
  echo "nbt_${SUPERUSER_API_KEY}.${SUPERUSER_API_TOKEN}" > "${REPO_DIR}/token"
  echo "fetch-spec: NetBox ${NETBOX_VERSION} left running at http://localhost:8000; stop it with make netbox-down"
  exit 0
fi

"${COMPOSE[@]}" down --volumes
rm -rf "${REPO_DIR}"
