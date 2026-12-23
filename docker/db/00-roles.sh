#!/bin/bash
set -euo pipefail

: "${POSTGRES_PASSWORD:?POSTGRES_PASSWORD is required}"
: "${AGORA_API_DB_PASSWORD:?AGORA_API_DB_PASSWORD is required}"
: "${AGORA_WORKER_DB_PASSWORD:?AGORA_WORKER_DB_PASSWORD is required}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<SQL
DO \$roles\$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'agora_api') THEN
    CREATE ROLE agora_api LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'agora_worker') THEN
    CREATE ROLE agora_worker LOGIN;
  END IF;
END
\$roles\$;
ALTER ROLE agora_api WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT;
ALTER ROLE agora_worker WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT;
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  --set=api_password="$AGORA_API_DB_PASSWORD" \
  --set=worker_password="$AGORA_WORKER_DB_PASSWORD" <<'SQL'
SELECT format('ALTER ROLE agora_api WITH PASSWORD %L', :'api_password') \gexec
SELECT format('ALTER ROLE agora_worker WITH PASSWORD %L', :'worker_password') \gexec
SQL
