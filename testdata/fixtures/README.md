# Synthetic test fixtures

All fixtures in this directory and all future fixture sources are synthetic.

- `api-contract.json` freezes identifiers, canonical token encoding, independently recomputable token/payload HMAC vectors, error families, in-memory limits, and cleanup/migration invariants.
- `region.json` freezes catalog projection, resolver/fallback, boundary, hole, antimeridian, and validation scenarios. Endpoint geometry outcomes are implemented by subtask 004-2.
- `scrubbing.json` freezes normalization, PII canaries, false positives, placeholders, overlap order, limits, and fail-closed semantics. Name/address dictionaries are implemented in subtask 004-4 with checked-in provenance.

Synthetic canaries include `Rowan Canary`, `atlas.canary@example.invalid`, `+44 020 7946 0958`, `fixture.example.invalid`, documentation-only IP `192.0.2.44`, and invented `123 Example Quay, Testville`. The HMAC secret is a fixed non-production fixture and `11111111-...` / `AAAAAAAA-...` UUIDs are deterministic vectors. The session token uses bytes `00..1f`; never use it outside tests. Coordinates in the endpoint fixture are examples, not real-user location data.

Names, addresses, email addresses, coordinates, reflection text, identifiers, provider responses, and cryptographic test values must not be copied from production or real people. Never add runtime secrets, private keys, real citizen reflections, or precise user locations.
