# Privacy and data boundaries

## Storage boundaries

`self` contains submissions and session/rate-limit state. `town` contains only aggregate snapshots and themes. There are no Town-to-Self foreign keys, source identifiers, precise locations, raw reflections, or session tokens in Town.

## Runtime credentials

- `agora_api` may read Town aggregates and insert Self submissions/sessions/rate limits, but cannot write Town, read aggregation runs, or delete submissions.
- `agora_worker` may read approved submission columns and perform worker aggregation and retention work, but cannot create sessions or submissions, read sessions/rate limits, or access HMAC/TLS secrets.
- `agora_migration` owns schema setup and the private migration ledger. Runtime roles cannot use it.

The API receives API database, TLS, install-HMAC, and payload-HMAC configuration but no AI credentials. The worker receives worker database and AI configuration but no TLS private key or HMAC secrets.

## Retention and logs

Retention deletes only `self.submissions` whose `created_at` has reached the 30-day retention boundary. It is idempotent and does not delete Town aggregates or unrelated Self rows. Raw reflections, precise coordinates, IP addresses, session tokens, DSNs, passwords, and provider payloads must not appear in logs.
