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

`self` contains submissions and session/rate-limit state. `town` contains only aggregate snapshots and themes. There are no Town-to-Self foreign keys, source identifiers, precise locations, raw reflections, or session tokens in Town.

- `agora_api` may read Town aggregates and insert Self submissions/sessions/rate limits, but cannot write Town, read aggregation runs, or delete submissions.
- `agora_worker` may read approved submission columns and perform worker aggregation and retention work, but cannot create sessions or submissions, read sessions/rate limits, or access HMAC/TLS secrets.
- `agora_migration` owns schema setup and the private migration ledger. Runtime roles cannot use it.

## Retention and logs

Retention deletes only `self.submissions` whose `created_at` has reached the 30-day boundary. It does not delete Town aggregates or unrelated Self rows. Raw reflections, precise coordinates, IP addresses, session tokens, DSNs, passwords, and provider payloads must not appear in logs.

Residual MVP risks include third-party keyboard behavior, OS/device screenshot behavior outside app control, coarse-country misclassification, reinstall/Sybil attempts, and local state clearing. Agora documents these limits rather than claiming perfect local-device control.
