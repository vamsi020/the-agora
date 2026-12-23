# PostgreSQL migrations

Migration 000001 creates isolated `self` and `town` schemas, initial tables and indexes, and least-privilege grants for `agora_api` and `agora_worker`. Migration 000002 (`000002_unlimited_submissions`) implements ADR 009: it drops `self.weekly_rate_limits` and removes `weekly_pseudonym` and `week_start` from `self.sessions`, leaving anonymous token hashes and timestamps only. The private `agora_migration.ledger` records applied versions and is inaccessible to runtime roles. Role passwords are set only by `docker/db/00-roles.sh`; migration SQL deliberately does not alter role passwords.

- `up` is the only operation Compose runs. It refuses to record migration 1 when unledgered `self` or `town` schemas already exist, then applies later additive migrations in version order.
- `version` lists migration ledger entries.
- `down` is manual and destructive. It requires `-confirm <version>` plus a typed `down <version>` phrase, refuses versions missing from the ledger, and keeps ledger deletion and schema SQL in one transaction.
- The 000002 down migration is explicitly lossy. It can reconstruct obsolete columns/table shape but cannot recover removed pseudonyms or historical weekly allowance rows. Do not use it for ordinary rollback; let existing anonymous sessions expire and retain accepted source data under normal retention.
- Down migrations are never invoked by Compose, restart, or rollback automation.

```sh
docker compose run --rm migrate down -confirm 2
```

The command removes only migration 000002's schema changes after explicit confirmation. `docker compose down` (without `-v`) preserves the named `agora-db` volume. Use no down migration or volume removal for ordinary rollback.
