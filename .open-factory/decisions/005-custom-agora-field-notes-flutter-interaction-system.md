---
id: 005-custom-agora-field-notes-flutter-interaction-system
title: Custom Agora Field Notes Flutter interaction system
status: accepted
source: documented
date: 2026-12-22
---

## Context

The user selected a custom visual system rather than the recommended Material 3 default. The interface must still communicate privacy, irreversibility, suppression, and stale AI output without social-feed patterns.

## Decision

Implement the Agora Field Notes system: warm paper/ink colors with civic teal, serif display typography and sans-serif body typography, a two-tab Write/Pulse structure, and a minimal privacy/region settings surface. Drafts and session tokens are memory-only; submission requires explicit confirmation and cannot be edited or deleted afterward. Define accessible light/dark tokens, 48dp minimum targets, dynamic type support, reduced motion, and explicit loading/offline/empty/suppressed/error/stale/partial-week states.

## Alternatives considered

- **Stock Material 3** — rejected by the user.
- **Editable weekly submissions** — rejected because a persisted edit credential would add identity-linkage and concurrency complexity.
- **Social feed patterns** — rejected because individual reflections must remain hidden.

## Consequences

- Custom tokens, typography licensing, golden tests, contrast checks, and accessibility semantics add design and maintenance work.
- Privacy and aggregation states become first-class UI contracts rather than incidental error handling.
