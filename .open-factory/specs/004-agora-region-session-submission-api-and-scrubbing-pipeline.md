---
id: 004-agora-region-session-submission-api-and-scrubbing-pipeline
title: Agora region session submission API and scrubbing pipeline
status: done
issue: 4
created: 2026-12-22T23:49:54.759Z
updated: 2026-12-23T17:57:53.237Z
---

# Agora region, session, submission API, scrubbing, and receipts

## Problem

The mobile client needs a privacy-preserving way to resolve a coarse country, obtain a short-lived anonymous session, and submit free-text reflections without persisting raw identity, precise location, or reflection text. Agora allows unlimited reflections per UTC week (ADR 009). Ambiguous retry, scrubbing, or error behavior could leak sensitive input or create unwanted duplicates before the AI worker ever runs.

## Goals

- Implement the exact region, session, submission, and receipt contracts updated by ADR 009 and consistent with spec 001.
- Resolve one-time coordinates offline to a versioned ISO country and always provide manual fallback.
- Issue anonymous 15-minute bearer sessions storing only token hashes, with no install identity or weekly pseudonym.
- Normalize, locally scrub, and payload-HMAC reflections before any database insert; allow unlimited accepted submissions per UTC week with idempotent per-UUID retries.
- Provide safe problem+json errors, non-sensitive logs/metrics, and fixed retention behavior.

## Non-goals

- Pulse/dashboard queries, AI clustering, prompt construction, or provider calls.
- Reflection edit/delete, accounts, blinded-token cryptography, precise/admin-1 location, third-party geocoding, or continuous location.
- Per-install identities, weekly pseudonyms, per-week submission quotas, `WEEKLY_LIMIT`, or any persisted per-person rate-limit record.
- Persistent raw-text idempotency records, IP logs, analytics SDKs, crash-report content, or real-user fixtures.
- Perfect multilingual PII detection or a guarantee that scrubbing catches every possible name/address.

## Data model and storage contract

### Source files and fixtures

- **cmd/api/main.go** — composition root, strict configuration, HTTPS server, graceful shutdown, API retention ticker.
- **internal/api/** — region/session/submission/receipt handlers, JSON validation, problem responses, request limits, safe route-template logs.
- **internal/auth/** — canonical UUID handling, random anonymous bearer generation, token-hash lookup/expiry.
- **internal/scrub/** — local normalizer/recognizers, checked-in English given-name/street-suffix dictionaries, and stable placeholders; no network calls.
- **internal/region/** — embedded versioned Natural Earth 1:50m Admin-0 catalog generated from the shared root source, ISO 3166-1 alpha-2 crosswalk, and offline point-in-polygon resolver.
- **internal/storage/** — transactional submission/idempotency operations and retention queries; no weekly rate-limit table.
- **migrations/000002_unlimited_submissions.up.sql / .down.sql** — additive ADR 009 migration dropping `self.weekly_rate_limits` and `self.sessions.weekly_pseudonym`/`week_start`; updates API role expectations and down-migration notes. Spec 006's worker migration is `000003_worker_runtime`.
- **regions/catalog.json** and **regions/geometry/** — shared canonical catalog source at repository root (catalog_version + sorted code/name entries; API-only geometry/source metadata). A deterministic generator writes `internal/region/catalog.gen.json` and `mobile/assets/regions/regions.json`; CI fails on regeneration diff.
- **testdata/fixtures/scrubbing.json, region.json, api-contract.json** — synthetic only, with expected outputs and canaries.
- **mobile/assets/regions/regions.json** (owned by spec 005) — generated mobile country-list projection (catalog_version + sorted code/name only, no geometry).

### Canonical identifiers and encodings

- UUIDs are canonical lowercase RFC 4122/9562 hyphenated strings (8-4-4-4-12 hex). Handlers accept ASCII case-insensitive UUIDs for path parameters and submission IDs and normalize them to lowercase before HMAC, storage, comparisons, and responses; malformed UUIDs return `VALIDATION_ERROR`.
- A UTC week starts Monday at 00:00 UTC. `week_start` is the UTC Monday date formatted `YYYY-MM-DD`; the server (never the client body/header) derives the current week at submission time.
- A session bearer token is 32 cryptographically random bytes encoded as unpadded base64url (43 ASCII characters). Only `SHA-256(raw token bytes)` (32 bytes) is stored; the raw token appears only in the creation response and client memory. Authorization uses the exact `Bearer <token>` scheme; missing, malformed, unknown, and expired tokens all return the same `401 SESSION_INVALID`. Sessions are anonymous and not bound to a UTC week.
- There is no install UUID, `X-Agora-Install-ID` header, weekly pseudonym, or install HMAC secret anywhere in the API or mobile client (ADR 009).

### Stored values

Use the self tables and privileges in spec 003 plus migration 000002, without identity or source links:

- sessions stores `token_hash` (PK), `created_at`, and `expires_at`. Raw token appears only in the creation response and client memory. The response may include advisory current `week_start`, but no week column is stored and sessions may cross the Monday boundary.
- submissions stores the client UUID, server-derived week, coarse region/catalog version, scrubbed text, payload HMAC, and non-sensitive processing metadata. It has no session, install, weekly pseudonym, IP, coordinate, user-agent, or raw-text column.
- `payload_hmac = HMAC-SHA256(AGORA_PAYLOAD_HMAC_SECRET, "agora-submission-v1:" + canonical lowercase submission UUID + ":" + week_start + ":" + region_code + ":" + catalog_version + ":" + normalized raw text)`, 32 bytes. All components are UTF-8 bytes; `week_start` is `YYYY-MM-DD` and `catalog_version` is unpadded base-10. Never use an unkeyed hash of reflection text.
- Migration 000002 drops `self.weekly_rate_limits` and drops `self.sessions.weekly_pseudonym` and `self.sessions.week_start` (with their constraints/indexes). `agora_api` keeps SELECT/INSERT/DELETE on `self.sessions` and `self.submissions`; no weekly-quota table or grant remains. Down migration recreates the removed objects as an explicitly lossy manual action; applied data cannot restore pseudonyms.
- `AGORA_HMAC_SECRET` is removed from API configuration, Compose, docs, and tests; `AGORA_PAYLOAD_HMAC_SECRET` remains required (≥32 bytes).
- The API janitor removes `self.sessions` with `expires_at <= now()`. The worker removes `self.submissions` with `created_at <= now() - interval '30 days'` under specs 001/003/006. All retention deletes are idempotent and never cascade into Town.

### Region catalog

- The canonical source lives at repository-root `regions/catalog.json` plus `regions/geometry/` and is the pinned **Natural Earth 1:50m Admin-0 Countries** dataset (public domain) with a checked-in ISO 3166-1 alpha-2 crosswalk. Document source URL/release, license, dataset checksum, crosswalk notes, and `catalog_version` in `docs/architecture.md` and `docs/api.md` (or a catalog README linked from both).
- `catalog_version` is a positive integer starting at 1 and increments whenever geometry, display names, codes, or crosswalk/mapping changes. A change requires regenerated fixtures and resolver tests.
- A deterministic generator (owned by spec 004; shared with spec 005) writes `internal/region/catalog.gen.json` for the server and `mobile/assets/regions/regions.json` for the client. The server embeds MultiPolygon geometry; `GET /v1/regions` and the mobile asset contain only `catalog_version`, uppercase ISO alpha-2 `code`, and English display `name` (no coordinates or polygons). CI regenerates both and fails on any diff, verifying version/codes/names parity.
- The public/manual list contains every supported alpha-2 catalog entry, sorted by display name then code.
- Resolution is offline and deterministic over MultiPolygon geometries including holes. Normalize/anticipate the antimeridian: polygons crossing ±180° are split or longitude-normalized and tested at the dateline; a point on a shared boundary counts as contained by each adjacent polygon.
- Contained in exactly one unambiguous mapped polygon → 200 with `region_code` and `catalog_version`. Contained in zero mapped polygons (ocean/unresolvable sliver) → 404 `REGION_NOT_RESOLVED`. Contained in more than one mapped polygon, or inside a disputed/unmapped/overlapping feature without a unique alpha-2 mapping → 409 `REGION_AMBIGUOUS`. Both 404/409 instruct manual selection and never echo coordinates.
- Documentation states that boundaries are operational data, not a political position.

## Public contracts and boundaries

### Common HTTP rules

- HTTPS only; JSON request/response; `Cache-Control: no-store` and `X-Content-Type-Options: nosniff` on every response including errors and health.
- JSON request routes require `Content-Type: application/json` (optional charset parameter); other media types return 400 `VALIDATION_ERROR`. Decoders reject unknown fields, trailing JSON values, non-finite or non-numeric values where numbers are required, and oversized bodies. Validation field paths never include rejected values.
- Request bodies are bounded by `http.MaxBytesReader`/streamed byte count: `/v1/regions/resolve` and `/v1/sessions` 1 KiB, `/v1/submissions` 16 KiB. Exceeding a limit returns 413 `BODY_TOO_LARGE` without reading further. `/v1/sessions` requires an empty body; a non-empty body under the limit returns 400 `VALIDATION_ERROR`.
- Errors use `application/problem+json`: `type` = `urn:agora:error:<code>`, stable short `title`, numeric `status`, fixed safe `detail` (no request values), `code`, `instance` (random opaque request ID), and optional `errors` array whose items contain only `field`, `status`, and `code`. Errors never echo field values. Example:
~~~
{
  "type": "urn:agora:error:VALIDATION_ERROR",
  "title": "Validation failed",
  "status": 400,
  "detail": "Request validation failed.",
  "code": "VALIDATION_ERROR",
  "instance": "b1d4c0f7c0e54f1a8f0e6a2f7c3b9d10",
  "errors": [{"field": "text", "status": 400, "code": "INVALID"}]
}
~~~
- Access logs contain only route template, status, latency, and random request ID — never query string, body, headers, IP, reflection, coordinate, install/session/submission identifiers, or token. Error logs use safe codes and instance IDs only. No metrics HTTP endpoint is added in spec 004; any in-process counters or log aggregation may carry route template/status class only and never install/session/submission/region labels. Do not rely on default server logs that may emit remote addresses or TLS details.
- Status/code mapping:
  - `VALIDATION_ERROR` 400: malformed JSON/content type, unknown/missing/invalid fields, malformed UUID path parameters, invalid/unknown region under the current catalog, invalid text, or non-empty session body.
  - `SESSION_INVALID` 401: missing/malformed Authorization, unknown or expired token. All auth failures are indistinguishable.
  - `RECEIPT_NOT_FOUND` 404, `REGION_NOT_RESOLVED` 404, `NOT_FOUND` 404 for unknown routes.
  - `METHOD_NOT_ALLOWED` 405 for unsupported methods (with `Allow`).
  - `SUBMISSION_CONFLICT` 409, `REGION_CATALOG_STALE` 409, `REGION_AMBIGUOUS` 409.
  - `BODY_TOO_LARGE` 413.
  - `NETWORK_LIMIT` 429 with a positive integer `Retry-After` seconds value until the applicable in-memory window/bucket permits a retry. There is no `WEEKLY_LIMIT` code or weekly quota response (ADR 009).
  - `SCRUBBER_UNAVAILABLE` 503, `STORAGE_UNAVAILABLE` 503, `RESOLVER_UNAVAILABLE` 503.

### GET /v1/regions

Response 200:
~~~
{
  "catalog_version": 1,
  "regions": [{"code": "US", "name": "United States"}]
}
~~~
The real response contains every supported catalog entry with `code` and English display `name` only, sorted by display name then code. No authentication, location permission, or geometry is required or returned.

### POST /v1/regions/resolve

Request body limit 1 KiB, `Content-Type: application/json`, additional properties forbidden:
~~~
{"latitude": 40.7128, "longitude": -74.0060}
~~~
Latitude must be a finite JSON number -90…90 and longitude -180…180; numeric strings, NaN, and infinities are invalid. Response 200 is `{"region_code":"US","catalog_version":1}`. `REGION_NOT_RESOLVED` 404, `REGION_AMBIGUOUS` 409, and `RESOLVER_UNAVAILABLE` 503 all direct the client to manual selection and never echo coordinates.

- Resolver limits: in-memory 30-request/hour token bucket per TCP peer (capacity 30, refill 30/hour, injectable clock; exceeding returns 429 `NETWORK_LIMIT` with `Retry-After`), and a global bounded resolver semaphore (default 4 concurrent resolutions; waiting requests proceed within the request context; saturation returns 503 `RESOLVER_UNAVAILABLE`).
- Client IP for every per-IP limit is parsed from the TCP peer (`RemoteAddr`) only. `X-Forwarded-For` and other forwarding headers are ignored and never trusted in MVP. Document that NAT/reverse-proxy deployments share one bucket per peer. Raw IP is held only in memory by the limiter, never logged or persisted.

### POST /v1/sessions

Request body is empty and limited to 1 KiB; non-empty body → 400 `VALIDATION_ERROR`; over limit → 413 `BODY_TOO_LARGE`. There is no install header or identifier (ADR 009).

- Before storing, enforce an in-memory rolling 15-minute window of 20 session creations per TCP peer; exceeding returns 429 `NETWORK_LIMIT` with integer `Retry-After`. Windows use an injectable clock and reset on process restart (documented residual risk).
- The handler generates 32 random bytes encoded as unpadded base64url, stores only `SHA-256(token)` with `created_at` and `expires_at = now + 15 minutes`, and discards the raw token. Sessions are anonymous and are not capped or rejected at a UTC week boundary. Response 201:
~~~
{
  "token": "<43-char unpadded base64url token>",
  "expires_at": "2026-12-23T12:15:00Z",
  "week_start": "2026-12-21"
}
~~~
`week_start` in the response is advisory current UTC-week metadata at creation only; it is not stored and does not bound session validity or submission week.

### POST /v1/submissions

Requires `Authorization: Bearer <43-char unpadded base64url token>`. Missing/malformed/unknown/expired tokens → 401 `SESSION_INVALID` with no distinction. Body limit 16 KiB, additional properties forbidden:
~~~
{
  "submission_id": "<random canonical UUIDv4>",
  "text": "<reflection>",
  "region_code": "US",
  "region_catalog_version": 1
}
~~~
- `submission_id` is a canonical UUID (client generates UUIDv4; server accepts any canonical UUID and lowercases it for HMAC/storage/receipt). `region_code` must be two uppercase ASCII letters and exist in the current catalog; `region_catalog_version` must be a positive integer. If the supplied version is not the current catalog version → 409 `REGION_CATALOG_STALE`. If the version matches but the code is absent → 400 `VALIDATION_ERROR`.
- Authenticate the token hash and expiry only; sessions are not week-bound. The server derives the current UTC `week_start` at submission time (never from a header or body). There is no weekly pseudonym, per-install limit, or cross-submission quota; distinct submission IDs in the same UTC week are all eligible to commit (ADR 009).
- Normalize text to Unicode NFC, convert CRLF/CR to LF, trim leading/trailing whitespace, and reject NUL and Unicode control characters other than LF and tab. Require 1–2,000 Unicode code points after normalization. All errors use field paths only and never echo values.
- Catalog validation happens before idempotent replay: a stale catalog version returns 409 `REGION_CATALOG_STALE`; clients reconcile existing acceptance through the receipt endpoint.
- Run local scrubbing before insertion. Placeholders are `[EMAIL]`, `[PHONE]`, `[URL]`, `[IP]`, `[ADDRESS]`, and `[PERSON]`. Scrubber timeout is 250 ms; error/timeout returns 503 `SCRUBBER_UNAVAILABLE` and stores/sends nothing. Scrubbed output above 8,000 Unicode code points returns 400 `VALIDATION_ERROR` without echoing text.
- Apply an in-memory 30-request/minute token bucket per TCP peer (capacity 30, refill 30/minute, injectable clock; exceeding returns 429 `NETWORK_LIMIT` with `Retry-After`). This is an availability guard, not a per-person quota; buckets reset on process restart and hold no persistence.
- Response 201: `{"submission_id":"…","week_start":"2026-12-21","status":"accepted"}`. Idempotent replay returns 200 with the original week/receipt. No response contains scrubbed/raw text, region history, identity, or aggregate data.

### GET /v1/submissions/{uuid}/receipt

The path UUID must be canonical; malformed → 400 `VALIDATION_ERROR`. The random UUID is a bearer capability; no session is required so a process-death recovery does not need persisted identity/session state. Valid unknown or retention-deleted UUID returns 404 `RECEIPT_NOT_FOUND`. Response 200 contains only:
~~~
{"submission_id":"…","week_start":"2026-12-21","status":"accepted"}
~~~
Processing state never changes the meaning of accepted. Apply an in-memory 60-request/minute per-TCP-peer limit (exceeding → 429 `NETWORK_LIMIT` with `Retry-After`) and no-store. Never return text, payload HMAC, region, install/session data, or processing errors.

### GET /v1/health

Preserves the Compose liveness contract: unauthenticated 200 `{"service":"api","status":"healthy"}` with no-store/nosniff; unsupported methods return 405 `METHOD_NOT_ALLOWED` problem+json. It does not query Self or Town and exposes no configuration.

## Behavioral invariants and state transitions

1. **Session state:** missing → active for 15 minutes from `created_at` → expired/deleted. Sessions are anonymous and may cross a UTC week boundary; the submission week is derived at request time. Missing, malformed, expired, or unknown tokens all receive the same 401 `SESSION_INVALID`.
2. **Submission normalization/scrubbing:** raw request memory → normalized memory → payload HMAC + scrubbed memory → transaction. Raw text is never written to Self, logs, metrics, traces, or provider calls. Mutable sensitive buffers are cleared where the Go implementation permits; no impossible guaranteed memory-erasure claim is made.
3. **Scrubber rules:** normalize; recognize longest matches first across URL/email/IP/phone/address/person patterns; tie-break equal-length matches by fixed category order EMAIL > URL > IP > PHONE > ADDRESS > PERSON; replace non-overlapping spans; preserve unrelated text and line breaks. Contact patterns (email/phone/URL/IP) are international. Person/address detection uses balanced deterministic English-centric heuristics: checked-in English given-name and street-suffix dictionaries plus honorific/context rules; it must pass the synthetic canary and false-positive fixtures. Other-language false negatives remain a documented residual risk, while dashboard non-publication of source text remains mandatory.
4. **Scrubber failure:** execution is bounded to 250 ms; a deadline, panic, or recognizer error returns 503 `SCRUBBER_UNAVAILABLE` and stores/sends nothing. No external or network scrubber exists.
5. **Idempotent transaction:** body, session, and catalog-version validation precede the transaction. The server derives the current UTC `week_start` and scrubs outside the DB transaction; inside one transaction acquire a transaction-scoped PostgreSQL advisory lock derived deterministically from the canonical `submission_id`, then SELECT the existing row by ID. If found, recompute payload HMAC using the stored `week_start` and the request's canonical region/catalog/normalized text and compare to the stored `payload_hmac` in constant time: match returns 200 with the original receipt, mismatch returns 409 `SUBMISSION_CONFLICT`. If absent, insert only the scrubbed submission with `processing_state=accepted` and commit. There is no weekly rate-limit row or weekly conflict; any error rolls back the insert.
6. **Concurrency and unlimited weekly submissions:** the submission-UUID advisory lock plus primary-key uniqueness makes concurrent identical retries serialize and return the original receipt; a unique `submission_id` conflict triggers one whole-transaction retry to recheck idempotency. Distinct submission IDs always insert independently, including in the same UTC week and from the same session; there is no weekly pseudonym, per-install allowance, or content-based deduplication (payload HMAC is per-UUID). Changing region never affects any other submission or quota.
7. **Uncertain outcome:** while the app remains alive, retry the same UUID and normalized payload. After process death, only the pending receipt UUID survives; GET receipt determines whether acceptance occurred. If not found, the client may edit or submit a fresh UUID; if accepted, the client shows the receipt and may still start another reflection. Receipt lookup is available until the 30-day source-retention deletion.
8. **Retention ownership and boundaries:** the API janitor runs at startup and on an hourly ticker, deleting `self.sessions WHERE expires_at <= now()`. The worker's hourly job deletes `self.submissions WHERE created_at <= now() - interval '30 days'` using `internal/retention`. Deletions are idempotent, inclusive at the boundary, leave Town and unrelated Self rows untouched, and on failure emit a safe alert/safe code without raw data and retry on the next run.
9. **Fail closed:** scrubber, catalog, resolver, database, or configuration failure never falls back to storing raw text, skipping validation, or calling an external scrubber/AI service.
10. **In-memory limiting:** per-TCP-peer buckets (sessions 20 per rolling 15 minutes, resolve 30/hour, submissions 30/minute, receipts 60/minute) and the resolver semaphore are in-memory and reset on process restart; TCP peer address is the only IP source and `X-Forwarded-For` is ignored. A bucket/semaphore failure or saturation returns the defined 429/503 code without persisting IP or identifiers. Document NAT/proxy shared-bucket behavior.

## UX and interaction nuances

N/A — this is an API issue. Mobile interaction, permission rationale, confirmation, offline/retry, and process-death messaging are owned by spec 005. API error codes/messages must be stable enough for that client to render safe generic states without displaying sensitive server details. There is no weekly-limit state or code for the client to render.

## Non-functional requirements and security

- Use constant-time HMAC comparison, cryptographically secure random tokens/UUID handling, strict JSON/body limits, bounded resolver/scrubber concurrency and timeouts, and in-memory token buckets. Do not log Authorization, request bodies, query strings, IP addresses, or coordinates. There is no install identifier to log.
- HTTPS server requires TLS 1.2+ and explicit server timeouts (read-header 5s, read 10s, write 15s, idle 60s) with graceful shutdown. Configuration fails fast (exit non-zero, no secret values logged) on missing/weak (<32-byte) `AGORA_PAYLOAD_HMAC_SECRET`, unavailable/invalid TLS files, or missing required environment; `AGORA_HMAC_SECRET` is no longer required (ADR 009). The API receives no AI credentials or egress network, and the worker receives no TLS private key or payload HMAC secret.
- TLS certificates are required; release builds never disable verification. Development CA trust is debug-only and documented in the Flutter/Compose specs.
- Scrubbing and region resolution are local and deterministic; no raw input leaves the API except the final scrubbed Self row.
- Per-IP rate limits and resolver semaphore are in-memory only; TCP peer address is the only source (X-Forwarded-For ignored). Shared NAT/proxy buckets and in-memory reset on process restart are documented limitations.
- Synthetic fixtures include unique canary person/email/address/phone/URL/IP values and false-positive cases such as ordinary capitalized words, product names, and numeric measurements. Checked-in name/street dictionaries include provenance/license notes. Region fixtures cover every catalog entry, holes, antimeridian, overlap/shared boundary, disputed/unmapped features, and catalog version.
- API p95 target is under 500 ms excluding deliberate rate-limit waits and infrastructure outages; scrubber timeout is 250 ms. Load tests use synthetic data and verify memory limits under concurrent retries.
- Residual risks are explicit: capability UUID disclosure (submission/receipt), repeated submissions by one participant inflating aggregate weight and thresholds (no weekly quota, ADR 009), scrubber false negatives/false positives (English-centric person/address heuristics), coarse-country misclassification, disputed-boundary manual fallback, shared NAT/proxy rate-limit buckets, and in-memory rate-limit reset on restart.
- No public metrics endpoint is added; logs use safe codes/route templates/request IDs only, and any internal counters avoid install/session/submission/region labels.

## Approach and alternatives

Implement ADR 002/007/008/009 directly with offline resolution (pinned Natural Earth 1:50m Admin-0 + ISO crosswalk), local scrubbing (balanced deterministic heuristics), anonymous short-lived sessions, TCP-peer-only in-memory limits, unlimited per-week submissions, and a single idempotent database transaction per submission UUID. Alternatives rejected: third-party geocoding/scrubbing, raw-text persistence for retry, account sessions, unkeyed text hashes, per-install weekly quotas or weekly pseudonym tables, trusting X-Forwarded-For, coarser/finer catalog geometry, or allowing edit/delete credentials in MVP.

## Acceptance scenarios

- [ ] **Happy path / manual region:** given a valid catalog country, when an anonymous session is created and a submission occurs, then only the token hash, scrubbed text, payload HMAC, and non-sensitive submission metadata are stored and a 201 accepted receipt is returned.
- [ ] **Happy path / unlimited weekly submissions:** given multiple accepted submissions by the same client/session in one UTC week, when each uses a distinct submission UUID, then each commits independently with its own server-derived week and no weekly-limit response or pseudonym table exists.
- [ ] **Happy path / approximate region:** given valid synthetic coordinates, when resolution runs, then the expected country/catalog version is returned and logs/storage contain no coordinates.
- [ ] **Edge / location fallback:** given denied permission at the client, an ocean point, or an ambiguous boundary, when resolution is requested or skipped, then the API/client safely supports manual country selection without guessing or exposing the point.
- [ ] **Edge / catalog contract:** given the pinned Natural Earth 1:50m Admin-0 + ISO crosswalk shared root source, when the catalog generator runs, then the API embedded catalog and mobile asset match version/codes/names with no geometry in mobile, oceans return 404, shared/disputed/overlapping features return 409, antimeridian/holes resolve deterministically, and no geometry is returned publicly.
- [ ] **Edge / text boundaries:** given 0, 1, 2,000, and 2,001 code points plus NFC/CRLF/control-character cases, when validation runs, then only specified valid inputs are accepted and errors never echo values.
- [ ] **Failure / scrubber:** given each synthetic PII canary, false-positive case, and an injected scrubber timeout, when submission runs, then recognized values use stable placeholders and timeout returns 503 with no database/provider/log copy of raw input.
- [ ] **Edge / idempotency:** given concurrent identical retries, when the transaction race is exercised, then exactly one submission row exists and all matching retries return the original receipt; same UUID with changed text returns 409; stale catalog returns 409 before replay.
- [ ] **Edge / week crossing and expiry:** given sessions created before Monday 00:00 UTC and used after it, when submissions run, then sessions remain valid until their 15-minute expiry, the server derives the new UTC week for each submission, and expired/unknown tokens produce identical 401 responses.
- [ ] **Edge / encoding and error contract:** given mixed-case/malformed UUIDs, 43-char unpadded tokens, unsupported content types, unknown routes/methods, and body oversize, when handled, then canonicalization and 400/401/404/405/413 problem URN responses match with no echoed values.
- [ ] **Edge / in-memory limits:** given the 20th/21st session per TCP peer in 15 minutes, 30/hour resolve, 30/minute submissions, 60/minute receipts, and spoofed X-Forwarded-For, when buckets exhaust, then 429 NETWORK_LIMIT with integer Retry-After uses only the TCP peer, resets on restart, and no IP is logged or persisted.
- [ ] **Failure / uncertain outcome:** given a lost 201 response followed by process death, when only the receipt UUID survives, then receipt reconciliation reports accepted without text or permits a fresh draft when no acceptance exists.
- [ ] **Edge / retention:** given 29/30-day source rows and expired sessions, when janitor/worker run twice, then only eligible rows are removed, no weekly rate-limit table or grant remains, and Town is untouched.
- [ ] **Failure / information leakage:** given malformed requests and downstream failures, when responses/logs/metrics are inspected, then schemas are correct and no body, header, query, coordinate, token, IP, install value, or canary value leaks.

## Open questions and decisions log

| Question | Decision | Status |
| --- | --- | --- |
| Weekly submission limit | Removed entirely per ADR 009: unlimited reflections per UTC week; no install UUID, weekly pseudonym, weekly rate-limit table, or WEEKLY_LIMIT response | confirmed |
| Session identity | Anonymous 15-minute bearer sessions storing only token hash; not bound to a UTC week | confirmed |
| Region granularity | Offline ISO country; ambiguous/outside points use manual selection | confirmed |
| Region catalog source | Shared root `regions/` from pinned Natural Earth 1:50m Admin-0 + checked-in ISO crosswalk; server-only geometry; deterministic generator outputs API and mobile code/name projections | confirmed |
| Session lifetime and creation limits | 15 minutes; in-memory 20 per TCP peer per rolling 15-minute window; 429 NETWORK_LIMIT + Retry-After | confirmed |
| Per-IP identity and abuse limits | TCP peer address only; ignore X-Forwarded-For; in-memory only (sessions 20/15m, resolve 30/h, submissions 30/min, receipts 60/min); NAT/proxy limitation documented | confirmed |
| Text limit | 1–2,000 normalized Unicode code points; 16 KiB request body | confirmed |
| PII language scope | International deterministic contact patterns; balanced deterministic English-centric name/address dictionaries + honorific/context rules; fixtures enforce | confirmed |
| Retry identity | Random submission UUID + payload HMAC; no identity or rate-limit foreign key | confirmed |
| Receipt recovery | Unguessable UUID capability returns accepted/week only | confirmed |
| Error contract | `urn:agora:error:<code>` problem type, fixed safe details, integer `Retry-After`; 503 `RESOLVER_UNAVAILABLE` on resolver saturation | confirmed |
| Observability | No metrics endpoint in MVP; safe structured logs only (route template/status/latency/request ID or safe codes) | confirmed |
| Config secrets | `AGORA_HMAC_SECRET` removed; only `AGORA_PAYLOAD_HMAC_SECRET` remains | confirmed |

No blocking questions remain.

## Subtasks

> **Parallelization:** Subtasks 2–4 can start after Subtask 1 where independent package ownership permits. Subtask 5 depends on 2–4; Subtask 6 depends on 5. Subtask 7 is the final integration/review gate.

1. **[ ] 004-1 — Freeze contracts, shared catalog source, fixtures, and migration 000002**
   - **Scope:** Establish shared HTTP/error/data contracts, shared root `regions/` catalog provenance and deterministic generator outputs, synthetic fixtures, and configuration invariants. Add migration `000002_unlimited_submissions` dropping `self.weekly_rate_limits` and `self.sessions.weekly_pseudonym`/`week_start` with updated grants and a manual lossy down path. Remove `AGORA_HMAC_SECRET` from config/docs/tests. Freeze exact route/path validation, problem URN mapping, integer Retry-After, placeholders, canonical UUID/token formats, and payload-HMAC vectors.
   - **Touchpoints:** `docs/api.md`, `docs/privacy.md`, `docs/architecture.md`, `testdata/fixtures/api-contract.json`, `testdata/fixtures/region.json`, `testdata/fixtures/scrubbing.json`, `.env.example`, `regions/`, `migrations/000002_unlimited_submissions.*`, and catalog generator scripts.
   - **Depends on:** None
   - **Review checkpoint:** yes (freezes shared public, HMAC, schema, fixture, catalog, and removal contracts used by every downstream slice)
   - **Done check:** Contract fixtures parse with a synthetic-only review; `go test ./...` validates fixture/schema/migration tests; migration 000002 applies and rolls back manually on disposable PostgreSQL; generator regeneration produces no diff; diff contains no real PII, geometry without documented provenance, install-identity residue, or runtime credentials.

2. **[ ] 004-2 — Implement region catalog, resolution endpoint, and generated mobile projection**
   - **Scope:** Implement the shared `regions/` catalog load and ISO crosswalk, deterministic region listing (English display name then code), offline point-in-polygon resolution with holes/antimeridian/overlap/disputed handling, manual-fallback outcomes, resolver TCP-peer bucket and bounded concurrency, `GET /v1/regions`, and `POST /v1/regions/resolve`. Generate `internal/region/catalog.gen.json` and `mobile/assets/regions/regions.json` (code/name/version only) from the shared source.
   - **Touchpoints:** `internal/region/`, `internal/api/`, `cmd/api/`, `regions/`, catalog generator, parity test, and region fixtures.
   - **Depends on:** Subtask 004-1
   - **Review checkpoint:** yes (crosses the API-to-region boundary and handles bounded concurrency and safe error behavior)
   - **Done check:** Unit/fixture tests cover all catalog entries, oceans, antimeridian, holes, ambiguous/shared boundaries, disputed/unmapped features, stale catalogs, body limits, TCP-peer rate limiter/clock, X-Forwarded-For ignored, no-coordinate logs, and API/mobile projection parity; `go test ./...` and HTTPS contract tests verify 200/404/409/429/503 schemas, Retry-After, and no-store/security headers.

3. **[ ] 004-3 — Implement anonymous sessions and bearer authentication**
   - **Scope:** Implement 32-byte unpadded base64url bearer generation, SHA-256 token-hash storage with `created_at`/`expires_at`, 15-minute expiry (no week cap or week-bound storage), in-memory rolling 20-per-15-minute TCP-peer session limit, and the shared bearer lookup used by submissions. All invalid/expired auth returns identical 401 `SESSION_INVALID`. Remove install-header parsing and HMAC secret usage.
   - **Touchpoints:** `internal/auth/`, `internal/storage/`, `internal/api/`, `cmd/api/`, and session queries/tests.
   - **Depends on:** Subtask 004-1
   - **Review checkpoint:** yes (crosses API/auth/storage boundaries and implements cryptographic, expiry, and in-memory limit logic)
   - **Done check:** Unit tests cover token entropy/encoding (43-char unpadded base64url), token-hash storage, 15-minute expiry across a simulated Monday boundary, rolling peer limit windows, and Retry-After; `go test -race ./...` plus real-PostgreSQL integration tests verify hashes—not raw tokens—are stored, sessions have no week/pseudonym columns, and identical 401 behavior leaks no auth state.

4. **[ ] 004-4 — Implement normalization, PII scrubbing, and payload HMAC primitives**
   - **Scope:** Implement NFC/CRLF/trimming/control validation, deterministic longest-match local scrubber with tie-break precedence and stable placeholders `[EMAIL]`, `[PHONE]`, `[URL]`, `[IP]`, `[ADDRESS]`, and `[PERSON]`, checked-in English given-name/street-suffix dictionaries with honorific/context rules, international contact patterns, and 250 ms fail-closed timeout. Freeze payload-HMAC construction and constant-time comparison. No network call or raw-text persistence is permitted.
   - **Touchpoints:** `internal/scrub/`, `internal/auth/`, `testdata/fixtures/scrubbing.json`, and scrubber-related API configuration.
   - **Depends on:** Subtask 004-1
   - **Review checkpoint:** yes (crosses API-to-security-adapter boundaries and imposes timeout/fail-closed behavior)
   - **Done check:** Unit/fixture tests cover Unicode code-point limits, NUL/control characters, NFC/CRLF, canaries, false positives (capitalized words, product names, measurements), overlap/tie-break ordering, dictionaries/provenance, 250 ms timeout injection, and payload-HMAC vectors; `go test -race ./...` verifies no scrubber egress or raw-fixture persistence.

5. **[ ] 004-5 — Implement transactional submissions and idempotency without weekly quotas**
   - **Scope:** Add `POST /v1/submissions` end to end: strict JSON/body validation, bearer session validation, catalog version/region validation, server-derived UTC `week_start`, normalization/scrub outside the transaction, per-TCP-peer 30/minute submissions bucket, transaction-scoped advisory lock derived from canonical submission UUID, replay payload-HMAC constant-time comparison, idempotent retry-on-unique-conflict, and rollback-safe insert. Remove weekly pseudonym/limit logic and `WEEKLY_LIMIT` handling. Return only the frozen receipt fields.
   - **Touchpoints:** `internal/api/`, `internal/storage/`, `internal/auth/`, `internal/scrub/`, `internal/region/`, and submission queries/tests.
   - **Depends on:** Subtasks 004-2, 004-3, and 004-4
   - **Review checkpoint:** yes (multi-step transaction, advisory locking, concurrency, and cross-package state workflow)
   - **Done check:** Real-PostgreSQL unit/integration tests prove concurrent identical retries serialize and return 200, mismatched UUID payloads return 409 `SUBMISSION_CONFLICT`, stale catalog returns 409 before replay, unknown region returns 400, distinct submission IDs in one week and across a Monday boundary all commit with server-derived weeks, the submissions bucket returns 429 NETWORK_LIMIT with Retry-After, rollback inserts no row on failure, and raw text is absent; `go test -race ./...` and black-box HTTPS contract tests cover all submission status families.

6. **[ ] 004-6 — Implement receipts, API session janitor, and worker retention**
   - **Scope:** Add `GET /v1/submissions/{uuid}/receipt` as a bearer-capability lookup with canonical path UUID validation and 60/minute TCP-peer limit returning a fixed accepted receipt. Implement the API janitor (startup and hourly) for expired sessions only and worker hourly retention for 30-day submissions using `internal/retention`. Preserve Town isolation and emit only safe alerts/codes.
   - **Touchpoints:** `internal/api/`, `internal/storage/`, `internal/retention/`, `cmd/api/`, `cmd/worker/`, retention jobs, and `docs/privacy.md`.
   - **Depends on:** Subtask 004-5
   - **Review checkpoint:** yes (receipt capability boundary, retention deletion, and privacy-sensitive scheduled state changes)
   - **Done check:** Unit/integration tests cover malformed/unknown UUID 400/404, accepted receipt content, 60/minute rate limiting, expired-session deletion, inclusive 29/30-day source boundaries, repeated janitor/worker runs, untouched Town rows, and retention failure safe alerts; `go test ./...` and disposable-Compose black-box checks verify no retained prohibited fields or sensitive logs.

7. **[ ] 004-7 — Complete security, observability, documentation, and contract verification**
   - **Scope:** Finish composition-root HTTPS/configuration guards (no `AGORA_HMAC_SECRET`) and explicit server timeouts, exact `urn:agora:error:<code>` problem responses, route-template logging with request IDs, metrics-label constraints, security headers, health/method behavior, Docker/Compose operation, and `docs/api.md`/`docs/privacy.md`/README documentation including shared catalog provenance and unlimited-submission limits. Run leak, concurrency, and load verification without real data or AI credentials.
   - **Touchpoints:** `cmd/api/main.go`, `internal/api/`, `docs/api.md`, `docs/privacy.md`, `docs/architecture.md`, `README.md`, `.env.example`, Compose files, and verification scripts.
   - **Depends on:** Subtask 004-6
   - **Review checkpoint:** yes (final cross-container security and operational review)
   - **Done check:** `go test ./...` and `go test -race ./...` pass locally; `go vet ./...` and `docker compose config --quiet` pass; the documented HTTPS contract suite passes against disposable Compose with synthetic canaries and verifies no body/header/query/token/IP/coordinate/canary leakage, exact problem codes/Retry-After, ignored X-Forwarded-For, no weekly-limit residue, and p95 below 500 ms excluding outages/rate-limit waits.

## Test plan

- **Unit / integration (engineer):** table-driven normalization and scrubber fixtures including false positives, region catalog/crosswalk parity, antimeridian/holes/shared-boundary/disputed cases, token/UUID vectors, session expiry and week-crossing eligibility, rolling limiter clocks, every JSON/error schema (including 400/401/404/405/409/413/429/503, problem URNs, Retry-After), transaction rollback, advisory-lock concurrency, concurrent distinct submissions within one week, receipt capability, and retention boundaries/ownership. Use sqlmock only for narrow query tests and real PostgreSQL for transaction/privilege behavior.
- **Black-box contract (qa):** call HTTPS endpoints externally with valid/invalid bodies and headers; verify status/problem schemas, no-store/security headers, canonicalization, idempotency, unlimited repeat submissions in a week, manual fallback, TCP-peer limits with spoofed X-Forwarded-For, safe logs, and raw-canary absence from all observable outputs.
- **Browser / E2E:** N/A at API layer. Spec 005 runs mobile grant/deny/process-death/offline/repeat-submission flows against this API.
- **AI provider:** N/A for spec 004; spec 006 owns provider/fake-provider verification.
- **Commands after implementation:** `go test ./...`; `go test -race ./...`; `go vet ./...`; `docker compose config --quiet`; the documented HTTPS contract suite against a disposable Compose stack. No real AI provider or real personal data is required. No verification is claimed during authoring.

## Documentation impact

Create `docs/api.md` with exact schemas/examples/problem table/Retry-After and `docs/privacy.md` with data-flow/retention/residual-risk tables (including TCP-peer in-memory limits, NAT/proxy shared buckets, restart resets, capability receipts, 30-day deletion, and unlimited weekly submissions with aggregate-weighting risk). Document the Natural Earth 1:50m Admin-0 source/release/license/checksum, shared root `regions/` source layout, generator outputs, and ISO crosswalk/`catalog_version` rules; document English-centric scrubber dictionaries/provenance, fixtures, and limits; remove install-identity and weekly-limit references from `docs/architecture.md`, `.env.example`, README, and Compose; update high-signal Go comments whenever contracts change.

## Rollout and rollback

Deploy additive schema migration 000002 and API changes behind a disabled mobile client, verify with synthetic canaries, then enable Write. Roll back to the previous compatible API without deleting sessions/submissions; expire sessions naturally. Rolling back migration 000002 would drop the weekly-limit capability and cannot recreate deleted pseudonyms; it is a manual, reviewed, lossy action and is not required for API rollback since the updated API has no weekly-limit dependency. Scrubber/catalog changes are versioned and require fixture evaluation before rollout. Permanent source deletion at 30 days is not a rollback mechanism.
