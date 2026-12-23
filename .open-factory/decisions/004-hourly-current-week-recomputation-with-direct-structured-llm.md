---
id: 004-hourly-current-week-recomputation-with-direct-structured-llm
title: Hourly current-week recomputation with direct structured LLM output
status: accepted
source: documented
date: 2026-12-22
---

## Context

The user selected hourly direct-LLM processing and recommended current-week recomputation was confirmed. Incremental clustering would make theme identity and retry behavior difficult to verify.

## Decision

Once per hour, recompute each current UTC region-week from all retained scrubbed submissions using batch-local aliases. Reuse prior theme keys where semantically appropriate, validate structured assignments server-side, compute counts and sentiment aggregates server-side, and atomically replace only the current Town snapshot. Finalize the preceding week before marking it immutable. A failed run leaves the last good snapshot visible with a stale indicator and retries the next hour. Use a provider-neutral Go interface with one OpenAI-compatible structured-output adapter; no embeddings, on-device AI, or federated learning.

## Alternatives considered

- **Incremental new-only processing** — rejected for cluster merge/split and duplicate-assignment complexity.
- **Independent hourly snapshots** — rejected because fragmented themes produce misleading trends.
- **Weekly-only processing** — rejected by the user in favor of hourly updates.
- **Embeddings plus LLM** — deferred until volume and quality measurements justify another provider and storage surface.

## Consequences

- Theme snapshots are coherent and retries are idempotent, but hourly recomputation costs more tokens as a week grows.
- Standard structured-output calls are used initially; provider Batch API discounts are deferred until latency and cost measurements justify their complexity.
- Schema, alias, PII, quotation, and suppression checks reduce but cannot eliminate semantic hallucination; curated evaluation and clear AI labeling remain mandatory.
