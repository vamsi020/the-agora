# Contributing to Agora

## Workflow

1. Work from an approved `.open-factory/specs/*.md` specification and linked GitHub issue.
2. Create a dedicated branch: `feat/<issue>-<slug>`, `fix/<issue>-<slug>`, or `refactor/<issue>-<slug>`.
3. Make a small vertical change. Freeze shared data contracts before dependent implementation.
4. Use Conventional Commits.
5. Update affected specs, ADRs, public API docs, privacy docs, and repository documentation in the same change.
6. Run relevant tests and fill the pull request template with evidence.

## Required checks

Run formatting, static analysis, unit/integration tests, secret scanning, dependency scanning, and Compose validation for changes in those areas. Never require a real provider credential or citizen fixture in ordinary CI.

Flutter changes require format, analyze, widget/unit tests, and accessibility checks. Go changes require format, vet/test, and vulnerability checks.

## Privacy and security

- Never commit `.env`, private keys, keystores, real reflections, precise coordinates, IP addresses, or session tokens.
- Test data must be synthetic and documented in `testdata/fixtures/README.md`.
- Do not reproduce an unintended secret or personal-data exposure in issues, chat, fixtures, or logs.
- Follow `.github/SECURITY.md` for vulnerability reports.
- CI never permits `pull_request_target` for build/test workflows.

## Pull requests

Fill every section of `.github/pull_request_template.md`. A PR must name its spec/issue, behavior change, privacy/security impact, test evidence, documentation updates, and confirmation that no secrets or real personal data were added.
