---
id: 008-tcp-peer-address-for-in-memory-api-ip-rate-limits
title: TCP peer address for in-memory API IP rate limits
status: accepted
source: documented
date: 2026-12-23
---

## Context

Spec 001/004 require in-memory per-IP limits for region resolution, session creation, and receipts without persisting or logging raw IPs. Behind NAT, container port publishing, or a reverse proxy, trusting forwarding headers can be spoofed; trusting them incorrectly can also collapse or misattribute client buckets. The MVP has no configured trusted proxy boundary.

## Decision

Derive the per-IP rate-limit key only from the TCP peer address (RemoteAddr). Ignore X-Forwarded-For and other forwarding headers in MVP. Keep raw peer addresses only in in-memory limiter state; never log or persist them. Use rolling/token buckets with injectable clocks, and document that clients behind a shared NAT, container bridge, or reverse proxy share one bucket. Resolver and scrubber/session/submission limits fail with safe 429 NETWORK_LIMIT + integer Retry-After or 503 codes as defined in spec 004.

## Alternatives considered

- **Trust X-Forwarded-For unconditionally** — rejected because clients can spoof values and evade limits or poison buckets.
- **Configurable trusted proxy CIDRs in MVP** — deferred; adds a deployment-specific trust configuration and test matrix not needed for the documented Compose topology.
- **Persisting IPs or derived IP hashes** — rejected because raw/derived network identifiers increase privacy and retention risk.

## Consequences

- Correct per-client limiting behind a reverse proxy requires a future explicit trusted-proxy design; MVP deployments should account for shared buckets.
- In-memory buckets and session limits reset on process restart and are best-effort, not abuse-proof.
- No IP or forwarding header appears in logs, metrics, or storage.
