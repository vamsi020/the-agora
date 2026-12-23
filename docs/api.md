# Agora API contract (issue 4)

This document defines the implemented issue-4 public contract. All issue-4 routes, storage boundaries, and failure contracts are covered by unit/integration checks and the independent HTTPS suite in `qa/contract004/`.

## Common rules

- HTTPS with TLS 1.2 or newer. Every response, including health and errors, uses `Cache-Control: no-store` and `X-Content-Type-Options: nosniff`.
- JSON request routes require `Content-Type: application/json` with an optional charset parameter, including `POST /v1/sessions` whose body must be empty. Bodies have strict byte limits, reject unknown properties and trailing values, and never echo rejected values.
- UUIDs are accepted case-insensitively at UUID-bearing inputs, then normalized to lowercase canonical `8-4-4-4-12` RFC 4122/9562 form. Malformed values are `VALIDATION_ERROR`.
- Server timeouts are read-header 5s, read 10s, write 15s, and idle 60s. The server supports graceful shutdown.
- There is no install UUID, `X-Agora-Install-ID`, weekly pseudonym, one-per-week limit, `WEEKLY_LIMIT` response, or persisted participant rate-limit record.
- Access logging may contain only route template, status, latency, and a random request ID. Bodies, headers, query strings, IP addresses, coordinates, reflection text, identifiers, and tokens are forbidden. If secure request-ID entropy is unavailable, the application refuses the request with a valid 503 `STORAGE_UNAVAILABLE` `problem+json` response carrying the fixed `p2-entropy-unavailable` marker; no route handler runs and the request is not access-logged.

## Routes

| Method | Path | Body limit | Authentication | Success |
| --- | --- | ---: | --- | --- |
| GET | `/v1/health` | n/a | none | 200 `{"service":"api","status":"healthy"}` |
| GET | `/v1/regions` | n/a | none | 200 catalog version and sorted code/name regions |
| POST | `/v1/regions/resolve` | 1 KiB | none | 200 `region_code`, `catalog_version` |
| POST | `/v1/sessions` | 1 KiB, must be empty | none | 201 token, expiry, advisory current week |
| POST | `/v1/submissions` | 16 KiB | `Bearer <token>` | 201 accepted receipt; 200 for matching replay |
| GET | `/v1/submissions/{uuid}/receipt` | n/a | none; UUID is a capability | 200 accepted receipt |

Unsupported methods return 405 `METHOD_NOT_ALLOWED` and `Allow`. Unknown paths return 404 `NOT_FOUND`.

### Region catalog and resolution

`GET /v1/regions` returns only `catalog_version` and `regions` (`code`, English `name`), sorted by name then code. See [`regions/README.md`](../regions/README.md) for source and generation rules.

Resolution input is exactly `{"latitude": number, "longitude": number}`. Latitude is finite and within -90…90; longitude is finite and within -180…180. One unambiguous mapped polygon returns `{"region_code":"US","catalog_version":1}`. No mapping returns 404 `REGION_NOT_RESOLVED`; multiple, disputed, overlapping, or unmapped mappings return 409 `REGION_AMBIGUOUS`; resolver saturation/failure returns 503 `RESOLVER_UNAVAILABLE`. Each failure directs the client to manual selection and never echoes coordinates.

The in-memory resolver limit is 30 completed resolver attempts per hour per TCP peer, with bounded nonblocking concurrency (default 4). Validation happens before a slot is reserved. The slot is reserved immediately before resolver admission and is released when admission fails or the resolver fails/cancels before producing a result; successful, not-resolved, and ambiguous resolver outcomes consume capacity. If all permits are occupied, the request immediately returns 503 `RESOLVER_UNAVAILABLE` rather than waiting. `RemoteAddr` is the only peer source; forwarding headers are ignored. Shared NAT/container/proxy peers therefore share a bucket. State resets on process restart.

### Sessions

`POST /v1/sessions` accepts an empty body and no install header or identifier. A raw token is 32 cryptographically random bytes encoded as 43-character unpadded base64url. Only `SHA-256(raw token bytes)` is stored. Sessions expire 15 minutes after creation, are not bound to a week, and may span Monday 00:00 UTC.

```json
{
  "token": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  "expires_at": "2026-12-23T12:15:00Z",
  "week_start": "2026-12-21"
}
```

The `week_start` response field is advisory creation-time metadata and is not stored. Session creation is limited in memory to 20 rolling requests per 15 minutes per TCP peer. The runtime stores only `token_hash`, `created_at`, and `expires_at`; bearer lookup uses `SHA-256(decoded token bytes)` and checks `expires_at > now()` in the same SQL query. Shared middleware intentionally maps missing, malformed, unknown, expired, and lookup failures to the same `401 SESSION_INVALID` problem response for later protected routes.

### Submissions and receipts

Submission input has no additional properties:

```json
{
  "submission_id": "11111111-1111-4111-8111-111111111111",
  "text": "A synthetic civic reflection.",
  "region_code": "US",
  "region_catalog_version": 1
}
```

The server derives the current UTC Monday `week_start`. It normalizes text to NFC, converts CRLF/CR to LF, trims leading/trailing whitespace, rejects NUL and controls except LF/tab, and requires 1–2,000 Unicode code points. A supplied stale catalog version returns 409 `REGION_CATALOG_STALE`; a missing current code returns 400 `VALIDATION_ERROR`.

The API is allowed unlimited distinct accepted submission UUIDs in a UTC week, including from one anonymous session. Retries use the same UUID: matching payloads return 200 with the original receipt; changed payloads return 409 `SUBMISSION_CONFLICT`. Catalog staleness is rejected before replay. Inside one transaction, PostgreSQL takes a deterministic transaction-scoped advisory lock for the canonical UUID, selects any existing row, and otherwise inserts only the scrubbed text and HMAC. A unique-key race retries the whole transaction once; all errors roll back. A replay recomputes and compares the HMAC with the stored server-derived week in constant time, so retries remain valid across Monday. Receipt content is always:

```json
{"submission_id":"11111111-1111-4111-8111-111111111111","week_start":"2026-12-21","status":"accepted"}
```

Receipt lookup needs no session. A malformed path UUID returns 400 `VALIDATION_ERROR`; a valid UUID with no source row (including a retention-deleted row) returns 404 `RECEIPT_NOT_FOUND`. A successful lookup always reports `accepted`, regardless of worker processing state, and never returns text, region, processing details, HMAC, or identity. It is limited in memory to 60 requests per minute per TCP peer; submissions are limited to 30 requests per minute per TCP peer.

### Payload HMAC

`AGORA_PAYLOAD_HMAC_SECRET` must contain at least 32 bytes. The 32-byte value is:

```text
HMAC-SHA256(secret,
  "agora-submission-v1:" + canonical_lowercase_submission_uuid + ":" +
  week_start + ":" + region_code + ":" + catalog_version_decimal + ":" +
  normalized_raw_text)
```

All components are UTF-8 bytes and comparisons are constant-time. Deterministic synthetic vectors live in `testdata/fixtures/api-contract.json`.

## Problem responses

Errors use `application/problem+json` and contain no rejected values:

```json
{
  "type": "urn:agora:error:VALIDATION_ERROR",
  "title": "Validation failed",
  "status": 400,
  "detail": "Request validation failed.",
  "code": "VALIDATION_ERROR",
  "instance": "b1d4c0f7c0e54f1a8f0e6a2f7c3b9d10",
  "errors": [{"field":"text","status":400,"code":"INVALID"}]
}
```

| Status | Codes |
| --- | --- |
| 400 | `VALIDATION_ERROR` |
| 401 | `SESSION_INVALID` |
| 404 | `RECEIPT_NOT_FOUND`, `REGION_NOT_RESOLVED`, `NOT_FOUND` |
| 405 | `METHOD_NOT_ALLOWED` |
| 409 | `SUBMISSION_CONFLICT`, `REGION_CATALOG_STALE`, `REGION_AMBIGUOUS` |
| 413 | `BODY_TOO_LARGE` |
| 429 | `NETWORK_LIMIT` |
| 503 | `SCRUBBER_UNAVAILABLE`, `STORAGE_UNAVAILABLE`, `RESOLVER_UNAVAILABLE` |

All 429 responses include a positive integer `Retry-After` in seconds until the applicable in-memory bucket permits retry. Missing, malformed, unknown, and expired session tokens are indistinguishable 401s.

## Scrubbing and failure

Local scrubbing exposes `scrub.Normalize` and `scrub.Process` to the submission adapter. `Process` normalizes and validates before starting a one-shot child copy of the API executable for recognition. The operating-system child boundary provides a hard 250 ms wall-clock deadline: the parent kills the worker on cancellation, so a stalled or non-cooperative recognizer cannot retain raw request memory in the serving process. Input/output use length-prefixed in-memory pipes, the worker is never reused, and child stderr is discarded. The recognizers themselves are private, finite, local algorithms with stable placeholders `[EMAIL]`, `[PHONE]`, `[URL]`, `[IP]`, `[ADDRESS]`, and `[PERSON]`. Scrubbed output is limited to 8,000 Unicode code points. A timeout, panic, recognizer error, or invalid context returns no result so the endpoint maps it to 503 without storing or sending text. There is no external scrubber.

The scrubber chooses the longest non-overlapping byte span first. Equal-length ties use `EMAIL > URL > IP > PHONE > ADDRESS > PERSON`. English-centric name/street heuristics use checked-in synthetic dictionaries and honorific/context rules; dictionary release and license notes are in `internal/scrub/data/PROVENANCE.md`. They can miss or over-match, which is a documented residual risk rather than a claim of perfect PII removal.

## Configuration invariants

The API requires `AGORA_API_DB_DSN`, `AGORA_PAYLOAD_HMAC_SECRET`, `AGORA_TLS_CERT_FILE`, and `AGORA_TLS_KEY_FILE`. It fails closed on missing/weak payload secrets, unavailable/invalid TLS files, or missing configuration, without logging secret values. `AGORA_HMAC_SECRET` is forbidden as an issue-4 requirement. The API receives no AI credentials; the worker receives no payload HMAC secret or TLS private key.

## Flutter client contract (issue 5)

# Mobile API contract

The Flutter client implements the spec-004 HTTPS shapes through `mobile/lib/api/agora_api_client.dart`. The compile-time `AGORA_API_BASE_URL` must be an absolute HTTPS origin without credentials, path, query, or fragment. Release transport uses platform trust stores; there is no trust-all callback or cleartext fallback.

## Request boundaries

- `GET /v1/regions` and `POST /v1/regions/resolve` choose a coarse country/catalog version. Coordinates are memory-only and one location resolution is performed per explicit user action.
- `POST /v1/sessions` uses an empty body and no install identity. The bearer token and expiry remain in memory only.
- `POST /v1/submissions` sends an immutable normalized UTF-8 snapshot frozen at confirmation. Draft edits cannot change retry bytes.
- `GET /v1/submissions/{submission_id}/receipt` is unauthenticated and returns only accepted receipt metadata.

All requests send `Cache-Control: no-store`. Connect, region/session/receipt, and submission timeouts are 5, 10, and 15 seconds. Problems are decoded only from exact `application/problem+json` shapes; response fragments and request bodies are never logged.

## Retry and recovery contract

An uncertain timeout, connection failure, 5xx, 401 after one in-client refresh, 409, or 429 keeps the pending UUID and permits only status reconciliation or an exact retry of the same UUID and frozen bytes.

A `REGION_CATALOG_STALE` response first checks the pending receipt. Accepted reconciles immediately; inconclusive lookup keeps StatusUnknown. Only a confirmed 404 permits catalog refresh and a **new UUID** request with the same normalized content and refreshed catalog version. The old pending marker is cleared before the new UUID is persisted and sent.

A process restart has only the pending UUID. Receipt acceptance is displayed without recovering draft content; confirmed 404 clears the marker and opens an empty editor; network failure leaves only status checking available.
