#!/usr/bin/env bash
set -euo pipefail

# Synthetic, disposable Compose runner. It uses non-default host ports so it
# can coexist with a developer stack, runs the public schema contract, and
# deliberately never invokes a down migration or touches unrelated projects.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
project="agora-contract004-$$"
export COMPOSE_PROJECT_NAME="$project"
export POSTGRES_PASSWORD="qa-local-postgres-only"
export AGORA_MIGRATION_DB_PASSWORD="qa-local-migration-only"
export AGORA_API_DB_PASSWORD="qa-local-api-only"
export AGORA_WORKER_DB_PASSWORD="qa-local-worker-only"
export AGORA_MIGRATION_DB_DSN="postgres://agora_migration:${AGORA_MIGRATION_DB_PASSWORD}@db:5432/agora?sslmode=disable"
export AGORA_API_DB_DSN="postgres://agora_api:${AGORA_API_DB_PASSWORD}@db:5432/agora?sslmode=disable"
export AGORA_WORKER_DB_DSN="postgres://agora_worker:${AGORA_WORKER_DB_PASSWORD}@db:5432/agora?sslmode=disable"
export AGORA_PAYLOAD_HMAC_SECRET="qa-synthetic-payload-secret-at-least-32-bytes"
export AGORA_AI_BASE_URL="https://api.example.invalid/v1"
export AGORA_AI_API_KEY="qa-invalid-provider-key"
export AGORA_AI_MODEL="qa-synthetic-model"
export AGORA_HTTPS_HOST_PORT="${AGORA_HTTPS_HOST_PORT:-18443}"
export AGORA_POSTGRES_HOST_PORT="${AGORA_POSTGRES_HOST_PORT:-15432}"

tls_dir="$root/dev-certs"
scratch_root="${TMPDIR:-/tmp}"
if [[ -d /tmp/opencode ]]; then
  scratch_root=/tmp/opencode
fi
scratch_prefix="$scratch_root/agora-contract004-scratch."
scratch_dir="$(mktemp -d "$scratch_prefix"XXXXXX)"
scratch_created=0
cleanup() {
  (cd "$root" && docker compose down >/dev/null 2>&1) || true
  if [[ "$scratch_created" == "1" && "$scratch_dir" == "$scratch_prefix"* && -d "$scratch_dir" ]]; then
    rm -rf -- "$scratch_dir"
  fi
}
trap cleanup EXIT
if [[ "$scratch_dir" != "$scratch_prefix"* || ! -d "$scratch_dir" ]]; then
  echo "refusing unvalidated contract scratch path" >&2
  exit 2
fi
scratch_created=1
chmod 0755 "$scratch_dir"

if [[ ! -f "$tls_dir/localhost.crt" || ! -f "$tls_dir/localhost.key" ]]; then
  if ! command -v openssl >/dev/null 2>&1; then
    echo "openssl is required to generate the disposable localhost TLS fixture" >&2
    exit 2
  fi
  tls_dir="$scratch_dir"
  openssl req -x509 -newkey rsa:2048 -nodes -days 1 \
    -subj '/CN=localhost' \
    -addext 'subjectAltName=DNS:localhost,IP:127.0.0.1' \
    -addext 'basicConstraints=critical,CA:TRUE' \
    -addext 'keyUsage=critical,digitalSignature,keyEncipherment,keyCertSign' \
    -keyout "$tls_dir/localhost.key" \
    -out "$tls_dir/localhost.crt" >/dev/null 2>&1
  # Compose mounts these files into a non-root container as UID 65532.
  chmod 0644 "$tls_dir/localhost.key" "$tls_dir/localhost.crt"
fi

export AGORA_TLS_CERT_SOURCE="$tls_dir/localhost.crt"
export AGORA_TLS_KEY_SOURCE="$tls_dir/localhost.key"
export AGORA_TLS_CA_SOURCE="$tls_dir/localhost.crt"
# Compose publishes IPv4 loopback only. Force the same address family in the
# client instead of depending on the runner's localhost IPv6 preference.
export AGORA_CONTRACT_BASE_URL="https://127.0.0.1:${AGORA_HTTPS_HOST_PORT}"
export AGORA_CONTRACT_CA_FILE="$tls_dir/localhost.crt"
export AGORA_CONTRACT_ADMIN_DSN="postgres://postgres:${POSTGRES_PASSWORD}@127.0.0.1:${AGORA_POSTGRES_HOST_PORT}/agora?sslmode=disable"
export AGORA_CONTRACT_RUN_LIMITS="${AGORA_CONTRACT_RUN_LIMITS:-0}"

cd "$root"
if [[ ! -f migrations/000002_unlimited_submissions.up.sql ]]; then
  echo "BLOCKED: issue #4 migration 000002 is absent from this worktree" >&2
  exit 3
fi
docker compose config --quiet
docker compose up --build --detach --wait db migrate api

# Run the non-mutating public and DB-observable contracts first.
run_limits="${AGORA_CONTRACT_RUN_LIMITS:-0}"
AGORA_CONTRACT_RUN_LIMITS=0 go test -tags=contract004 ./qa/contract004 -count=1 -v
if [[ "$run_limits" == "1" ]]; then
  for endpoint in sessions resolve submissions receipts; do
    docker compose restart api
    for _ in $(seq 1 30); do
      if go test -tags=contract004 ./qa/contract004 -run '^TestContractCommonHealthAndNotFound$' -count=1 >/dev/null 2>&1; then
        break
      fi
      sleep 1
    done
    AGORA_CONTRACT_RUN_LIMITS=1 AGORA_CONTRACT_LIMIT_ENDPOINT="$endpoint" \
      go test -tags=contract004 ./qa/contract004 -run '^TestContractRateLimitsIgnoreSpoofedForwardingHeaders$' -count=1 -v
  done
fi

docker compose stop db
for _ in $(seq 1 20); do
  status=$(curl --silent --output "$scratch_dir/storage-response.json" --write-out '%{http_code}' \
    --cacert "$AGORA_CONTRACT_CA_FILE" -H 'Content-Type: application/json' \
    --request POST "$AGORA_CONTRACT_BASE_URL/v1/sessions" || true)
  if [[ "$status" == "503" ]]; then
    grep -q 'STORAGE_UNAVAILABLE' "$scratch_dir/storage-response.json"
    break
  fi
  sleep 1
done
if [[ "${status:-}" != "503" ]]; then
  echo "storage outage returned ${status:-no-response}, want 503 STORAGE_UNAVAILABLE" >&2
  exit 1
fi
docker compose start db
for _ in $(seq 1 30); do
  if docker compose exec -T db pg_isready -U postgres -d agora >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
docker compose restart api
for _ in $(seq 1 30); do
  if curl --silent --fail --cacert "$AGORA_CONTRACT_CA_FILE" "$AGORA_CONTRACT_BASE_URL/v1/health" >/dev/null; then
    break
  fi
  sleep 1
done

AGORA_CONTRACT_RUN_LOAD=1 go test -tags=contract004 ./qa/contract004 -run '^TestContractLoadP95$' -count=1 -v

docker compose logs --no-color api >"$scratch_dir/api.log"
if grep -Eq 'qa\.person@example\.invalid|555-010-0199|qa\.example\.invalid|192\.0\.2\.77|60\.0000,-160\.0000|query-secret|Synthetic contact' "$scratch_dir/api.log"; then
  echo 'contract log leak canary detected' >&2
  exit 1
fi
