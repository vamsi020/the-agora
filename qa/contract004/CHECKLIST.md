# Spec 004 acceptance matrix (black-box)

Legend: **Automated** = disposable HTTPS/DB/Compose check; **Unit** = deterministic internal implementation test (not externally forceable); **N/A** = outside approved API scope.

| ID | Contract scenario | Verification / observable invariant | State |
|---|---|---|---|
| C01 | HTTPS, health, common errors | TLS 1.2+, 200 health; `no-store`/`nosniff`; exact problem schema, 404, 405 + `Allow` | Automated |
| C02 | JSON/content/body | JSON-only including session empty bodies; optional charset; malformed/unknown/trailing; 1/16 KiB limits; 413; no echo | Automated |
| C03 | Country catalog | Positive version, code/name only, sorted, no geometry; documented source/parity | Automated public shape; generation/parity is CI/unit |
| C04 | Resolver boundaries | Known point 200, ocean 404, manual fallback, no coordinate echo | Automated public HTTP; overlap/disputed fixtures Unit |
| C05 | Anonymous session | 201, 43-char token, ~15m, exact keys, hash-only storage, no install ID | Automated public + DB |
| C06 | Session invalid auth | Missing/malformed/unknown/expired token all 401; expired synthetic DB state indistinguishable | Automated public + DB |
| C07 | Submission normalization | 1/2000 accepted, 0/2001 rejected, NUL/control, field-only errors; NFC/CRLF verified by engine fixture tests | Automated public boundaries; normalization canary Unit |
| C08 | Scrubbing/placeholders | Email/URL/IP/phone scrubbed in stored row, HMAC bytes, response/raw/log canaries absent | Automated public + DB/log; timeout 503 Unit (requires injected recognizer) |
| C09 | Submission/catalog | Current uppercase accepted; stale 409 before replay; current absent 400; UUID canonicalized | Automated |
| C10 | Idempotency | Concurrent retries 1×201/remainder 200, changed payload 409, stale-before-replay 409 | Automated |
| C11 | Unlimited weekly submissions | Distinct UUIDs from same session commit 201; no weekly table/pseudonym | Automated + DB |
| C12 | Week/expiry | Session lifetime and advisory week; synthetic expired token; server-derived submission week | Automated; pre/post-Monday injected clock Unit |
| C13 | Receipts | UUID capability exact fields; malformed 400; unknown/retention-deleted 404 | Automated public + DB transition |
| C14 | Rate limits | 20/21 session, 30/31 resolve, 30/31 submission, 60/61 receipt; integer Retry-After; restart reset | Automated in isolated API restarts |
| C15 | XFF/spoof resistance | Rotating forwarding header cannot bypass each TCP-peer bucket; logs/DB contain no IP/canary | Automated limits + log/schema |
| C16 | Fail closed | Storage outage returns 503 safe code; scrubber/rollback and resolver errors store/send nothing raw | Automated storage outage; injected scrubber/catalog/resolver errors Unit |
| C17 | Migration 000002 | Weekly table/columns absent; required fields/privileges; lossy down documented | Automated DB + migration/unit |
| C18 | Retention | Expired session and retained/deleted receipt transitions; repeated deletion; 29/30-day boundaries | Automated DB transition; scheduler invocation Unit |
| C19 | Leak resistance | Responses, logs, and DB omit raw/body/header/query/token/IP/coordinate/canaries | Automated response + DB + captured Compose logs |
| C20 | Configuration/operations | Startup config validation; role/network/TLS secrets; explicit timeouts | CI Compose config + Unit; worker/AI egress boundary docs |
| C21 | Load | 100-request synthetic catalog load; p95 <500ms and concurrent safety | Automated disposable HTTPS |
| C22 | UX/browser | API-only; mobile UI is spec 005 | N/A by approved spec |

## Minimal failing-repro format

- **Test:** `qa/contract004/<file>:<name>`
- **Spec criterion:** Cxx / acceptance sentence
- **Expected:** exact status/code/body/storage invariant
- **Observed:** sanitized response/log/query result
- **Repro:** exact `curl` or `go test -run ...` against a fresh disposable stack
- Never include real data or secret values in evidence.
