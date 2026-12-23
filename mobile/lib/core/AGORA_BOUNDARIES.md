# Agora client boundaries

This document records contract invariants for later subtasks; it is not an implementation adapter.

- Persistent storage exposes exactly the coarse `region_preference` and non-content `pending_receipt` recovery keys. Do not add arbitrary string writes or content, credential, accepted-receipt, or identity methods.
- The immutable submission snapshot is the retry payload source after confirmation. Never reconstruct it from mutable editor state after an uncertain outcome.
- Anonymous session responses and bearer tokens are memory-only.
- Coordinates are request-scoped inputs to the region resolver and must not be copied into state, logs, semantics, or persistence.
- The app rejects insecure API origins at configuration construction. Debug CA trust is platform-local; release trust remains with the OS.
- Ports are dependency boundaries. Platform adapters and feature state machines are implemented by later subtasks.
