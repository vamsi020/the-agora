---
id: 001-containerized-go-and-flutter-monorepo-with-isolated-self-and
title: Containerized Go and Flutter monorepo with isolated Self and Town schemas
status: accepted
source: documented
date: 2026-12-22
---

## Context

The repository is empty and the PRD requires the same local and deployed stack, a single-language Go backend, PostgreSQL isolation, and no serverless or Kubernetes complexity.

## Decision

Use one repository with a root Go module, mobile/ Flutter application, and Docker Compose api, worker, db, and migration services. PostgreSQL schemas self and town have separate ownership and privileges. Only the worker reads scrubbed Self source rows and writes Town aggregates. Town has no foreign keys or identifiers pointing to Self.

## Alternatives considered

- **Separate client and backend repositories** — rejected because shared API/privacy contract changes would be harder to review atomically.
- **One PostgreSQL schema** — rejected because technical isolation is a core trust boundary.
- **Serverless or Kubernetes** — rejected for MVP operational complexity and local/deployment drift.

## Consequences

- Local and deployed topology remain aligned and schema privileges can be tested.
- Migrations, least-privilege roles, and compose health checks become explicit deliverables.
- A future scale-driven managed-service change requires a new ADR.
