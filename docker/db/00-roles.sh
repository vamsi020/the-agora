#!/bin/bash
set -euo pipefail

: "${POSTGRES_PASSWORD:?POSTGRES_PASSWORD is required}"
: "${AGORA_MIGRATION_DB_PASSWORD:?AGORA_MIGRATION_DB_PASSWORD is required}"
: "${AGORA_API_DB_PASSWORD:?AGORA_API_DB_PASSWORD is required}"
: "${AGORA_WORKER_DB_PASSWORD:?AGORA_WORKER_DB_PASSWORD is required}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<SQL
DO \$roles\$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'agora_migration') THEN
    CREATE ROLE agora_migration LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'agora_api') THEN
    CREATE ROLE agora_api LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'agora_worker') THEN
    CREATE ROLE agora_worker LOGIN;
  END IF;
END
\$roles\$;
ALTER ROLE agora_migration WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT;
ALTER ROLE agora_api WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT;
ALTER ROLE agora_worker WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT;
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  --set=migration_password="$AGORA_MIGRATION_DB_PASSWORD" \
  --set=api_password="$AGORA_API_DB_PASSWORD" \
  --set=worker_password="$AGORA_WORKER_DB_PASSWORD" \
  --set=database_name="$POSTGRES_DB" <<'SQL'
SELECT format('ALTER ROLE agora_migration WITH PASSWORD %L', :'migration_password') \gexec
SELECT format('ALTER ROLE agora_api WITH PASSWORD %L', :'api_password') \gexec
SELECT format('ALTER ROLE agora_worker WITH PASSWORD %L', :'worker_password') \gexec
SELECT format('REVOKE CONNECT ON DATABASE %I FROM PUBLIC', :'database_name') \gexec
SELECT format('REVOKE CREATE ON DATABASE %I FROM PUBLIC, agora_api, agora_worker', :'database_name') \gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO agora_migration, agora_api, agora_worker', :'database_name') \gexec
SELECT format('GRANT CREATE ON DATABASE %I TO agora_migration', :'database_name') \gexec
CREATE SCHEMA IF NOT EXISTS agora_migration AUTHORIZATION agora_migration;
REVOKE ALL ON SCHEMA agora_migration FROM PUBLIC, agora_api, agora_worker;
GRANT USAGE ON SCHEMA agora_migration TO agora_migration;
SQL
