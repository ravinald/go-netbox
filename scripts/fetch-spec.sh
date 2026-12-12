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

# netbox-community/netbox-demo-data publishes one dump per minor release. Pinned so a
# rerun loads the same rows and the recorded responses under testdata/ only change
# when NetBox does.
DEMO_DATA_REF="faeae5904a29ce6ad519a3de270ca218a7b050f9"

# The dump must load into an empty database before NetBox starts, so NetBox's own
# migrations bring it up to the patch release under test. A NetBox minor with no dump
# yet takes the newest earlier one, for the same reason.
load_demo_data() {
  local major="${NETBOX_VERSION%%.*}" rest="${NETBOX_VERSION#*.}" sql="${REPO_DIR}/demo.sql" m
  "${COMPOSE[@]}" up --detach --quiet-pull --wait postgres
  for ((m = ${rest%%.*}; m >= 0; m--)); do
    rm -f "${sql}"
    if curl --silent --fail --location --output "${sql}" \
      "https://raw.githubusercontent.com/netbox-community/netbox-demo-data/${DEMO_DATA_REF}/sql/netbox-demo-v${major}.${m}.sql"; then
      echo "fetch-spec: loading demo data netbox-demo-v${major}.${m}.sql"
      break
    fi
  done
  if [ ! -s "${sql}" ]; then
    echo "fetch-spec: no demo data for NetBox ${major}.x at ${DEMO_DATA_REF}" >&2
    exit 1
  fi
  # The dump assigns ownership to a postgres role that netbox-docker's database lacks,
  # and empties search_path, which hides the ltree operators its triggers compare with.
  sed -e '/ OWNER TO /d' \
    -e "s/^SELECT pg_catalog.set_config('search_path', '', false);$/SET search_path = public, pg_catalog;/" \
    "${sql}" |
    "${COMPOSE[@]}" exec -T postgres psql --quiet -v ON_ERROR_STOP=1 -U netbox -d netbox > /dev/null
}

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
if [ -n "${KEEP_NETBOX:-}" ]; then
  load_demo_data
fi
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
