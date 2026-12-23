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
