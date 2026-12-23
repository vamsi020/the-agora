# PostgreSQL migrations

Migration 000001 creates isolated `self` and `town` schemas, initial tables and indexes, and least-privilege grants for `agora_api` and `agora_worker`. The private `agora_migration.ledger` records applied versions; it is inaccessible to runtime roles. Role passwords are set only by `docker/db/00-roles.sh` during database initialization; migration SQL deliberately does not alter role passwords.

- `up` is the only operation Compose runs. It refuses to record migration 1 when unledgered `self` or `town` schemas already exist.
- `version` lists migration ledger entries.
- `down` is manual and destructive. It requires `-confirm <version>` plus a typed `down <version>` phrase, refuses versions missing from the ledger, and keeps the ledger deletion and schema SQL in one transaction.
- Down migrations are never invoked by Compose, restart, or rollback automation.

```sh
docker compose run --rm migrate down -confirm 1
```

The down command drops the 000001 schema objects after explicit confirmation. `docker compose down` (without `-v`) preserves the named `agora-db` volume. Use no down migration or volume removal for ordinary rollback.
