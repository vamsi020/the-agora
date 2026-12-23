---
id: 004-agora-region-session-submission-api-and-scrubbing-pipeline
title: Agora region session submission API and scrubbing pipeline
status: approved
issue: 4
created: 2026-12-22T23:49:54.759Z
updated: 2026-12-23T00:13:57.231Z
---

# Agora region, session, submission API, scrubbing, and receipts

## Problem

The mobile client needs a privacy-preserving way to resolve a coarse country, obtain a short-lived session, and submit one weekly reflection without persisting raw identity, precise location, or reflection text. Ambiguous retry, scrubbing, or error behavior could create duplicates or leak sensitive input before the AI worker ever runs.

## Goals

- Implement the exact region, session, submission, and receipt contracts frozen in spec 001.
- Resolve one-time coordinates offline to a versioned ISO country and always provide manual fallback.
- Exchange a secure-storage install UUID for a 15-minute bearer session while storing only token hashes and weekly HMACs.
- Normalize, locally scrub, and payload-HMAC reflections before any database insert; enforce one accepted submission per UTC week with idempotent retries.
- Provide safe problem+json errors, non-sensitive logs/metrics, and fixed retention behavior.

## Non-goals

- Pulse/dashboard queries, AI clustering, prompt construction, or provider calls.
- Reflection edit/delete, accounts, blinded-token cryptography, precise/admin-1 location, third-party geocoding, or continuous location.
- Persistent raw-text idempotency records, IP logs, analytics SDKs, crash-report content, or real-user fixtures.
- Perfect multilingual PII detection or a guarantee that scrubbing catches every possible name/address.

## Data model and storage contract

### Source files and fixtures

- **cmd/api/main.go** — composition root, strict configuration, HTTPS server, graceful shutdown.
- **internal/api/** — region/session/submission/receipt handlers, JSON validation, problem responses, request limits, safe route-template logs.
- **internal/auth/** — install UUID validation, weekly HMAC, random bearer generation, token-hash lookup/expiry.
- **internal/scrub/** — local normalizer/recognizers and stable placeholders; no network calls.
- **internal/region/** — embedded versioned country catalog and offline point-in-polygon resolver.
- **internal/storage/** — transactional submission/idempotency/rate-limit operations and retention queries.
- **testdata/fixtures/scrubbing.json, region.json, api-contract.json** — synthetic only, with expected outputs and canaries.

### Stored values

Use the self tables and privileges in spec 003 without adding identity or source links:

- sessions stores SHA-256(bearer token), weekly_pseudonym, week_start, created_at, expires_at. Raw token appears only in the creation response and client memory.
- weekly_rate_limits stores weekly_pseudonym + week_start + created_at only. It has no submission ID.
- submissions stores the client UUID, server-derived week, coarse region/catalog version, scrubbed text, payload HMAC, and non-sensitive processing metadata. It has no session, install, weekly pseudonym, IP, coordinate, user-agent, or raw-text column.
- weekly_pseudonym = HMAC-SHA256(AGORA_HMAC_SECRET, "agora-weekly-v1:" + YYYY-MM-DD week_start + ":" + canonical lowercase install UUID), 32 bytes.
- payload_hmac = HMAC-SHA256(AGORA_PAYLOAD_HMAC_SECRET, "agora-submission-v1:" + submission UUID + ":" + week_start + ":" + region_code + ":" + catalog_version + ":" + normalized raw text), 32 bytes. Never use an unkeyed hash of reflection text.
- API janitor deletes expired sessions and rate-limit rows older than seven days. Worker deletes submissions at 30 days under spec 003/005. Deletion is idempotent and never cascades into Town.

### Region catalog

The checked-in catalog contains catalog_version, ISO alpha-2 code, display name, and offline Admin-0 geometry/source metadata. GET results are sorted by display name then code. Disputed/ambiguous boundaries and points outside all features return a manual-selection result rather than an uncertain automated assignment. Documentation states that boundaries are operational data, not a political position.

## Public contracts and boundaries

### Common HTTP rules

- HTTPS only; JSON request/response; Cache-Control: no-store and X-Content-Type-Options: nosniff on every endpoint.
- Decoders reject unknown fields, trailing JSON values, invalid content types, and oversized bodies. Validation field paths never include rejected values.
- Errors use application/problem+json: type (URN), title, status, detail (safe fixed message), code, instance (random request ID), and optional errors array with field/status/code only.
- Access logs contain route template, status, latency, and random request ID only—never query string, body, headers, IP, reflection, coordinate, or token. Metrics have no install/session/submission/region labels.
- Codes: VALIDATION_ERROR 400; SESSION_INVALID 401; RECEIPT_NOT_FOUND or REGION_NOT_RESOLVED 404; SUBMISSION_CONFLICT, REGION_CATALOG_STALE, or REGION_AMBIGUOUS 409; BODY_TOO_LARGE 413; WEEKLY_LIMIT or NETWORK_LIMIT 429 with Retry-After; SCRUBBER_UNAVAILABLE or STORAGE_UNAVAILABLE 503.

### GET /v1/regions

Response 200:
~~~
{
  "catalog_version": 1,
  "regions": [{"code": "US", "name": "United States"}]
}
~~~
The real response contains every supported catalog entry. No authentication or location permission is required.

### POST /v1/regions/resolve

Request body limit 1 KiB, additional properties forbidden:
~~~
{"latitude": 40.7128, "longitude": -74.0060}
~~~
Latitude must be -90…90 and longitude -180…180; numeric strings/NaN/infinity are invalid. Response 200 is {"region_code":"US","catalog_version":1}. REGION_NOT_RESOLVED 404 and REGION_AMBIGUOUS 409 both tell the client to choose manually and never echo coordinates. Apply an in-memory 30-request/hour IP token bucket and a global bounded resolver concurrency limit; raw IP is not persisted.

### POST /v1/sessions

Header X-Agora-Install-ID must be one canonical UUID. Request body is empty and limited to 1 KiB. The handler immediately computes the current weekly HMAC, generates 32 random bytes encoded as base64url, stores only its SHA-256 hash, and discards the raw install value. Response 201:
~~~
{
  "token": "<base64url-256-bit-token>",
  "expires_at": "2026-12-23T12:15:00Z",
  "week_start": "2026-12-21"
}
~~~
Expiry is 15 minutes after creation, capped at the next Monday 00:00 UTC. Sessions never cross weeks. Session creation has in-memory limits of 5 per weekly pseudonym and 20 per IP per 15 minutes. HMAC secret rotation occurs only at a week boundary.

### POST /v1/submissions

Requires Authorization: Bearer <token>. Body limit 16 KiB, additional properties forbidden:
~~~
{
  "submission_id": "<random UUIDv4>",
  "text": "<reflection>",
  "region_code": "US",
  "region_catalog_version": 1
}
~~~
- Authenticate the token hash, expiry, and current week; derive weekly_pseudonym from the session, never from a submission field.
- Normalize text to Unicode NFC, convert CRLF/CR to LF, trim leading/trailing whitespace, and require 1–2,000 Unicode code points. Reject NUL/control characters except LF/tab. Region must exist in the stated catalog; a stale version returns REGION_CATALOG_STALE.
- Run local scrubbing before insertion. Stable placeholders are [EMAIL], [PHONE], [URL], [IP], [ADDRESS], and [PERSON]. Scrubber timeout is 250 ms; error/timeout returns SCRUBBER_UNAVAILABLE and stores/sends nothing. Scrubbed output above 8,000 code points returns VALIDATION_ERROR without echoing text.
- Response 201: {"submission_id":"…","week_start":"2026-12-21","status":"accepted"}. Idempotent replay returns 200 with the original week/receipt. No response contains scrubbed/raw text, region history, identity, or aggregate data.

### GET /v1/submissions/{uuid}/receipt

The random UUID is a bearer capability; no session is required so a process-death recovery does not need persisted identity/session state. Valid unknown UUID returns 404 RECEIPT_NOT_FOUND. Response 200 contains only:
~~~
{"submission_id":"…","week_start":"2026-12-21","status":"accepted"}
~~~
Processing state never changes the meaning of accepted. Apply an in-memory 60-request/minute IP limit and no-store. Never return text, payload HMAC, region, install/session data, or processing errors.

## Behavioral invariants and state transitions

1. **Session state:** missing → active for at most 15 minutes within one UTC week → expired/deleted. Invalid, expired, wrong-week, or unknown tokens all receive the same 401 SESSION_INVALID.
2. **Submission normalization/scrubbing:** raw request memory → normalized memory → payload HMAC + scrubbed memory → transaction. Raw text is never written to Self, logs, metrics, traces, or provider calls. Mutable sensitive buffers are cleared where the Go implementation permits; no impossible guaranteed memory-erasure claim is made.
3. **Scrubber ordering:** normalize; recognize longest matches first across URL/email/IP/phone/address/person patterns; replace non-overlapping spans; preserve unrelated text and line breaks. Deterministic international email/phone/URL/IP patterns apply to all input. MVP person-name/postal-address evaluation is English-centric; other-language false negatives are a documented residual risk, while dashboard non-publication of source text remains mandatory.
4. **Idempotent transaction:** scrub outside the DB transaction; inside one transaction acquire a PostgreSQL transaction advisory lock derived from submission_id, then SELECT the existing ID. If found, recompute payload HMAC using the stored week and compare in constant time: match returns 200, mismatch returns 409 SUBMISSION_CONFLICT. If absent, insert weekly_rate_limits first, then the scrubbed submission with processing_state=accepted, and commit. Any error rolls back both.
5. **Concurrency:** the submission-UUID advisory lock makes concurrent identical retries serialize and return the original receipt. Different submission IDs with the same weekly pseudonym race on the weekly primary key; exactly one commits and the other receives 429 WEEKLY_LIMIT. A unique submission_id conflict triggers one whole-transaction retry to recheck idempotency.
6. **Weekly state:** the server uses current UTC Monday week_start. A 429 response does not reveal another person’s submission, text, region, or identity. Changing region does not alter the weekly pseudonym or permit a second submission.
7. **Uncertain outcome:** while the app remains alive, retry the same UUID and normalized payload. After process death, only the pending receipt UUID survives; GET receipt determines whether acceptance occurred. If not found, the client may create a fresh draft/UUID; if accepted, it must not submit again that week.
8. **Retention:** expired sessions are removed opportunistically and hourly; rate limits older than seven days and source rows older than 30 days are removed by idempotent jobs. A retention failure emits a safe alert and retries, never a raw-data log.
9. **Fail closed:** scrubber, catalog, database, or configuration failure never falls back to storing raw text, skipping rate limits, or calling an external scrubber/AI service.

## UX and interaction nuances

N/A — this is an API issue. Mobile interaction, permission rationale, confirmation, offline/retry, and process-death messaging are owned by spec 005. API error codes/messages must be stable enough for that client to render safe generic states without displaying sensitive server details.

## Non-functional requirements and security

- Use constant-time HMAC comparison, cryptographically secure random tokens/UUID handling, strict JSON/body limits, server timeouts, bounded resolver/scrubber concurrency, and in-memory token buckets. Do not log Authorization or X-Agora-Install-ID.
- TLS certificates are required; release builds never disable verification. Development CA trust is debug-only and documented in the Flutter/Compose specs.
- The API container has no AI credentials or egress network. Scrubbing and region resolution are local and deterministic; no raw input leaves the API except the final scrubbed Self row.
- Synthetic fixtures include unique canary person/email/address/phone/URL/IP values and false-positive cases such as ordinary capitalized words, product names, and numeric measurements.
- API p95 target is under 500 ms excluding deliberate rate-limit waits and infrastructure outages; scrubber timeout is 250 ms. Load tests use synthetic data and verify memory limits under concurrent retries.
- Residual risks are explicit: install reinstall/Sybil bypass, capability UUID disclosure, scrubber false negatives/false positives, coarse-country misclassification, and in-memory IP rate-limit reset on restart.

## Approach and alternatives

Implement ADR 002/003 directly with offline resolution, local scrubbing, short-lived sessions, and a single idempotent database transaction. Alternatives rejected: third-party geocoding/scrubbing, raw-text persistence for retry, account sessions, unkeyed text hashes, storing a rate-limit→submission foreign key, or allowing edit/delete credentials in MVP.

## Acceptance scenarios

- [ ] **Happy path / manual region:** given a valid catalog country and new install, when session creation and submission occur, then only token hash/weekly HMAC/scrubbed text/payload HMAC are stored and a 201 accepted receipt is returned.
- [ ] **Happy path / approximate region:** given valid synthetic coordinates, when resolution runs, then the expected country/catalog version is returned and logs/storage contain no coordinates.
- [ ] **Edge / location fallback:** given denied permission at the client, an ocean point, or an ambiguous boundary, when resolution is requested or skipped, then the API/client safely supports manual country selection without guessing or exposing the point.
- [ ] **Edge / text boundaries:** given 0, 1, 2,000, and 2,001 code points plus NFC/CRLF/control-character cases, when validation runs, then only specified valid inputs are accepted and errors never echo values.
- [ ] **Failure / scrubber:** given each synthetic PII canary and an injected scrubber timeout, when submission runs, then recognized values use stable placeholders and timeout returns 503 with no database/provider/log copy of raw input.
- [ ] **Edge / idempotency:** given concurrent identical retries, when the transaction race is exercised, then exactly one row/rate-limit key exists and all matching retries return the original receipt; same UUID with changed text returns 409.
- [ ] **Failure / weekly limit:** given two different UUIDs for one weekly pseudonym, when both race, then exactly one commits and the other receives 429 without learning any other submission data.
- [ ] **Edge / week and expiry:** given sessions near Monday 00:00 UTC and expired/wrong-week tokens, when used, then expiry is capped/rejected consistently and a new week requires a new session.
- [ ] **Failure / uncertain outcome:** given a lost 201 response followed by process death, when only the receipt UUID survives, then receipt reconciliation reports accepted without text or permits a fresh draft only when no acceptance exists.
- [ ] **Edge / retention:** given 29/30-day source rows, expired sessions, and 6/7-day rate limits, when janitors run twice, then only eligible rows are removed and Town is untouched.
- [ ] **Failure / information leakage:** given malformed requests and downstream failures, when responses/logs/metrics are inspected, then schemas are correct and no body, header, query, coordinate, token, IP, or canary value leaks.

## Open questions and decisions log

| Question | Decision | Status |
| --- | --- | --- |
| Region granularity | Offline ISO country; ambiguous/outside points use manual selection | confirmed |
| Session lifetime | 15 minutes, capped at UTC week end | confirmed for this draft |
| Text limit | 1–2,000 normalized Unicode code points; 16 KiB request body | confirmed for this draft |
| PII language scope | International deterministic contact patterns; English-centric name/address evaluation with documented residual risk | confirmed for this draft |
| Retry identity | Random submission UUID + payload HMAC; no identity/rate-limit foreign key | confirmed |
| Receipt recovery | Unguessable UUID capability returns accepted/week only | confirmed for this draft |

No blocking questions remain.

## Subtasks

Deferred to /plan. Expected order: freeze problem/JSON schemas and synthetic fixtures; implement catalog/session primitives; implement normalization/scrubbing; implement transactional submission/idempotency; add receipts/retention; complete contract/leak/concurrency tests and docs.

## Test plan

- **Unit / integration (engineer):** table-driven normalization and scrubber fixtures, region boundary/antimeridian/ambiguous cases, HMAC/token expiry, every JSON/error schema, transaction rollback, advisory-lock concurrency, weekly races, receipt capability, and retention boundaries. Use sqlmock only for narrow query tests and real PostgreSQL for transaction/privilege behavior.
- **Black-box contract (qa):** call HTTPS endpoints externally with valid/invalid bodies and headers; verify status/problem schemas, no-store/security headers, idempotency, weekly limits, manual fallback, safe logs/metrics, and raw-canary absence from all observable outputs.
- **Browser / E2E:** N/A at API layer. Spec 005 runs mobile grant/deny/process-death/offline flows against this API.
- **Commands after implementation:** go test ./...; go test -race ./...; go vet ./...; docker compose config --quiet; the documented HTTPS contract suite against a disposable Compose stack. No real AI provider or real personal data is required. No verification is claimed during authoring.

## Documentation impact

Create docs/api.md with exact schemas/examples/errors and docs/privacy.md with data-flow/retention/residual-risk tables. Document region dataset source/license/version and scrubbing fixtures/limits. Update README troubleshooting, .env.example, OpenAPI (if generated), and high-signal Go comments whenever contracts change.

## Rollout and rollback

Deploy additive schema/API changes behind a disabled mobile client, verify with synthetic canaries, then enable Write. Roll back to the previous compatible API without deleting sessions/submissions; expire sessions naturally rather than revoking by raw install identity. Scrubber/catalog changes are versioned and require fixture evaluation before rollout. Permanent source deletion at 30 days is not a rollback mechanism.
