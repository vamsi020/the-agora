# Privacy and data boundaries

## Mobile local state

The mobile secure-storage port allows only coarse non-content values:

| Value | Contents | Lifetime |
| --- | --- | --- |
| `region_preference` | ISO country code and catalog version | Until the user explicitly changes country or app data is removed |
| `pending_receipt` | Random submission UUID | Written before send; cleared after definitive acceptance or confirmed not-found reconciliation |

Draft text, normalized text, coordinates, session tokens, permission timestamps, placemarks, payload hashes, install values in transit, and request bodies are memory-only. Process death loses the draft; no draft or reflection is recoverable from local storage. Accepted receipt metadata is kept only in process memory and the current-week server state remains authoritative.

Android stores encrypted envelopes in `agora_secure`, backed by a Keystore key and excluded by backup/data-extraction rules. iOS uses non-synchronizable, this-device-only Keychain items. Storage failure is fail-closed: there is no plaintext fallback.

Location is explicitly requested only after rationale and a user action. Android declares coarse location only; iOS requests when-in-use location. One fix is sent over HTTPS for country resolution and then discarded. Denial, timeout, ambiguous response, or offline resolution returns to manual country selection.

Sensitive Write surfaces use Android `FLAG_SECURE` and an iOS inactive-scene shield. These reduce app-switcher/screenshot exposure on supported systems but do not control every OS, vendor, third-party keyboard, or device-management policy. Keyboard prediction/autofill is disabled where Flutter/platform APIs permit; third-party keyboard behavior remains a documented residual risk.

## Server schemas and roles

After migration 000002, `self.sessions` contains only a SHA-256 bearer-token hash, `created_at`, and `expires_at`. Sessions are anonymous, last 15 minutes, and may cross a UTC week boundary. The API never accepts or stores an install UUID, install HMAC, weekly pseudonym, or persisted participant weekly counter.


`self.submissions` stores a client-generated random UUID, server-derived UTC Monday, country/catalog version, scrubbed text, keyed payload HMAC, and non-sensitive processing metadata. It has no raw text, session link, install link, IP, coordinate, user-agent, or weekly pseudonym. `self.weekly_rate_limits` does not exist after 000002. Distinct submission UUIDs in one UTC week all remain eligible, regardless of session or participant.

`town` contains only aggregate snapshots and themes. There are no Town-to-Self foreign keys, source identifiers, precise locations, raw reflections, or session tokens in Town.

## Request and scrubbing flow

Raw reflection text and precise coordinates exist only in bounded request memory. Coordinates are resolved locally to a pinned country catalog, then discarded. Text is normalized and locally scrubbed before a database insert; recognized synthetic canaries become `[EMAIL]`, `[PHONE]`, `[URL]`, `[IP]`, `[ADDRESS]`, or `[PERSON]`. The scrubber has a 250 ms hard child-process deadline, checked-in synthetic English dictionaries, and only length-prefixed in-memory pipe I/O to a one-shot worker; no network or persistence I/O occurs. A timeout, panic, or recognizer error returns no partial result, so nothing is stored or sent. The submission transaction receives only the scrubbed text and keyed payload HMAC, never normalized/raw text. It serializes one UUID with a transaction advisory lock, selects for idempotent replay, and rolls back on every insertion or storage error. No external scrubber, geocoder, or network call handles these inputs.

The random submission UUID is a bearer receipt capability. Receipt lookup reveals only the UUID, accepted state, and original server-derived week. It deliberately does not require a session, so mobile process recovery can reconcile an uncertain response without persistent identity. UUID disclosure can reveal acceptance metadata until retention deletion; this risk is accepted rather than hidden.

## Runtime credentials and roles

- `agora_api` may read/write/delete `self.sessions`, select/insert `self.submissions`, and read Town public aggregates. It cannot write Town, read aggregation runs, delete submissions, or receive AI credentials.
- `agora_worker` may read approved submission columns and perform aggregation/30-day retention work, but cannot create sessions or submissions or read sessions, token hashes, payload HMAC, or TLS secrets.
- `agora_migration` owns schema setup and the private migration ledger. Runtime roles cannot use it.

The API requires `AGORA_API_DB_DSN`, `AGORA_PAYLOAD_HMAC_SECRET` (at least 32 bytes), and TLS files. `AGORA_HMAC_SECRET` is forbidden. The worker receives worker database and AI configuration but no TLS private key or payload HMAC secret.

## Limiting and logs

Availability limits are in-memory per TCP peer: 20 accepted session creations per 15 minutes, 30 completed resolver attempts per hour, 30 accepted/conflicted submissions per minute, and 60 receipt requests per minute. Requests rejected during validation do not consume session, resolution, or submission capacity. A resolution reservation is released if resolver admission or the resolver itself fails or is canceled before producing a result; completed 200/404/409 outcomes consume capacity. The resolver also has bounded concurrency. `RemoteAddr` is the only peer source; forwarding headers are ignored. Raw addresses are never logged or persisted. Limits reset on process restart and are not per-person quotas. NAT, container publishing, or a reverse proxy may make unrelated clients share one bucket.

Logs may contain only route templates, status, latency, random request IDs, and safe error codes. Raw reflections, scrubbed text, precise coordinates, IP addresses, session tokens, identifiers, DSNs, passwords, and provider payloads are forbidden. No public metrics endpoint is introduced in issue 4.

## Retention

- API janitor: delete sessions where `expires_at <= now()` at startup and hourly.
- Worker: delete submissions where `created_at <= now() - interval '30 days'`.

Both deletes are idempotent and inclusive at the boundary. They do not touch Town or unrelated Self rows. The API runs session cleanup synchronously at startup and hourly; the worker runs submission cleanup at each hourly tick. Failures emit only `SESSION_RETENTION_FAILED` or `SUBMISSION_RETENTION_FAILED` safe alert codes and retry on the next run. Permanent source deletion is not a rollback mechanism.

## Residual risks

- Unlimited participation permits one person to contribute multiple rows and more aggregate weight; thresholds count submissions, not citizens.
- Receipt UUID disclosure exposes only limited accepted/week metadata but remains a capability risk.
- Name/address scrubbing is balanced but English-centric and can have false positives or false negatives; other-language PII detection is incomplete.
- Coarse-country classification and disputed boundaries can be wrong or ambiguous; manual selection remains available.
- In-memory limits reset on restart and can be shared by NAT/proxy peers. No raw or derived IP is persisted to compensate.
- Country boundaries in the catalog are operational data, not a political position.

