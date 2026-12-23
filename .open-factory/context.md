# Project Context

## Overview

Agora is an open-source, privacy-first civic reflection application. Citizens submit one free-text reflection per UTC week and read AI-generated, macro-level community pulse snapshots. Individual reflections never appear in a public feed. MVP uses one-time approximate device location resolved to a country-level region, with manual country selection as a fallback.

## Stack

- Flutter iOS and Android client in mobile/; thin client, no on-device AI or federated learning.
- Go module github.com/vamsi020/the-agora with cmd/api, cmd/worker, and cmd/migrate entry points.
- PostgreSQL with strictly separated self and town schemas; no cross-schema foreign keys from Town to Self.
- Docker Compose services api, worker, db, and one-shot migrations; the same stack is used locally and for deployment.
- Server-side direct-LLM semantic clustering through a provider-neutral Go interface and an OpenAI-compatible structured-output adapter.

## Architecture

- The Flutter client keeps drafts and session tokens in memory, stores only a random install UUID and minimal non-content preferences/receipt metadata in platform secure storage, and communicates over HTTPS.
- The API creates short-lived sessions, enforces one submission per install HMAC per UTC week, scrubs PII before persistence or AI use, and serves read-only Town aggregates.
- Raw reflection text, precise coordinates, IP addresses, and session tokens are never persisted or logged. Raw install UUIDs persist only in client secure storage; server-side raw values are request-memory only and are never logged or persisted.
- Scrubbed source text remains in self for 30 days. The worker recomputes each current UTC region-week hourly and atomically replaces Town snapshots; closed weeks are immutable. Failed runs preserve the last good snapshot and retry the next hour.
- Town contains no source submission IDs, batch aliases, verbatim reflections, precise location, or identity keys. Dashboards suppress region-weeks below 20 submissions and themes below 5 submissions. Snapshot lifecycle states explicitly distinguish partial/final and suppressed_partial/suppressed_final.

## Specifications

All seven specifications are approved, READY, and linked to GitHub task issues #1–#7.

- 001-agora-mvp-privacy-first-weekly-civic-pulse — issue #1; umbrella/shared contracts.
- 002-agora-repository-security-and-governance-foundation — issue #2; repository, license, governance, and CI.
- 003-agora-docker-compose-stack-and-isolated-postgresql-schemas — issue #3; Compose, migrations, schemas, and roles.
- 004-agora-region-session-submission-api-and-scrubbing-pipeline — issue #4; region/session/submission/receipt APIs and scrubbing.
- 005-agora-flutter-check-in-and-secure-local-state — issue #5; custom design foundation, secure state, onboarding, and Write.
- 006-agora-hourly-batch-ai-worker-and-town-aggregation — issue #6; direct-LLM worker and atomic Town publication.
- 007-agora-pulse-api-and-custom-flutter-trending-dashboard — issue #7; Pulse API and accessible custom trends.

## Conventions

- Implementation is read-only for the architect; engineers execute approved specs through the orchestrator.
- Use Conventional Commits, small vertical pull requests, and spec-linked issues.
- Go and Flutter unit/integration tests, API contract tests, database isolation tests, widget/golden/accessibility checks, and fake-provider worker tests are required. Real provider calls and real credentials are never required in CI.
- Secrets are environment-injected; .env, keys, keystores, build artifacts, and local configuration are gitignored and secret scanning is mandatory.
- Public API, privacy, architecture, README, and contributor documentation must change with their contracts.

## Goals

- User approved the umbrella and six child specs on 2026-12-23. They were published as GitHub task issues #1–#7 on 2026-12-23, and issue numbers are persisted in spec frontmatter.
- Implement in waves: 002; 003; 004; 005 and 006 in parallel; then 007, freezing shared contracts before dependent work.
- Preserve candid weekly participation while making re-identification, location exposure, prompt injection, hallucination, and stale/failed aggregation visible and testable risks.
- Deliver the custom Flutter visual system with accessible loading, offline, empty/suppressed, error, stale, and partial-week states.
- Keep MVP bounded: no accounts, public feed, comments, likes, push notifications, precise/continuous location, post-submit edit/delete, on-device AI, embeddings, serverless, or Kubernetes.

## Issue publication

- Created and verified seven open GitHub issues with the task label and authoritative spec references. Spec frontmatter links were read back successfully.
- #1 — https://github.com/vamsi020/the-agora/issues/1 — MVP umbrella.
- #2 — https://github.com/vamsi020/the-agora/issues/2 — repository/security foundation.
- #3 — https://github.com/vamsi020/the-agora/issues/3 — Compose and isolated schemas.
- #4 — https://github.com/vamsi020/the-agora/issues/4 — region/session/submission API and scrubbing.
- #5 — https://github.com/vamsi020/the-agora/issues/5 — Flutter check-in and secure local state.
- #6 — https://github.com/vamsi020/the-agora/issues/6 — hourly AI worker and Town aggregation.
- #7 — https://github.com/vamsi020/the-agora/issues/7 — Pulse API and Flutter dashboard.
- Next delivery step: /plan #2, then #3 and #4; plan #5 and #6 after their dependencies; #7 last. Implementation has not started.
