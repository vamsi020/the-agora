---
id: 002-agora-repository-security-and-governance-foundation
title: Agora repository security and governance foundation
status: done
issue: 2
created: 2026-12-22T23:48:24.186Z
updated: 2026-12-23T02:00:45.395Z
---

# Agora repository, security, and governance foundation

## Problem

The public repository currently has only a placeholder README. Without explicit hygiene and governance, later implementation could leak credentials, real user text, location data, or third-party assets and could make the privacy claims impossible to audit.

## Goals

- Establish an Apache-2.0 open-source foundation with clear ownership, contributor, security, and third-party asset provenance rules.
- Block secrets, private keys, keystores, local environment files, real reflection/location fixtures, and build artifacts from version control.
- Add reproducible CI for Go, Flutter, Compose validation, secret scanning, and dependency vulnerability scanning without requiring real credentials.
- Create accurate orientation documentation and templates that link every change to its spec/issue and verification evidence.

## Non-goals

- Implementing product API, database, worker, or Flutter behavior in this issue.
- Using real production secrets, real citizen reflections, precise coordinates, or personal data in tests/documentation.
- Requiring paid services, real LLM calls, or write-worthy CI tokens for ordinary pull requests.
- Claiming that automated scanning proves the absence of all vulnerabilities or PII.

## Data model and storage contract

No product persistent data is introduced. This issue owns these exact repository files and constraints:

- **.gitignore** — exclude .env and .env.* except .env.example; dev-certs/; *.pem, *.key, *.p12, *.jks, *.keystore and mobile signing stores; .dart_tool/, Flutter build/, coverage/, Go binaries/test outputs, IDE/local files. Do not ignore migrations, public schemas, fixtures, licenses, or documentation.
- **.env.example** — placeholders only for POSTGRES_PASSWORD, AGORA_API_DB_PASSWORD, AGORA_WORKER_DB_PASSWORD, AGORA_MIGRATION_DB_DSN, AGORA_API_DB_DSN, AGORA_WORKER_DB_DSN, AGORA_HMAC_SECRET, AGORA_PAYLOAD_HMAC_SECRET, AGORA_TLS_CERT_FILE, AGORA_TLS_KEY_FILE, AGORA_AI_BASE_URL, AGORA_AI_API_KEY, and AGORA_AI_MODEL. It also documents non-secret numeric defaults for AGORA_AI_CONTEXT_TOKENS, AGORA_AI_DAILY_INPUT_TOKEN_BUDGET, and AGORA_AI_DAILY_OUTPUT_TOKEN_BUDGET. Every credential value is empty or an obvious placeholder. DSNs must use the separate role passwords without inconsistent duplication.
- **LICENSE** — Apache License 2.0 for original project code. **NOTICE** and docs/third-party.md record Natural Earth/dataset provenance and font licenses; bundled fonts use SIL OFL and include their license texts. Approval of this spec includes the Apache-2.0 choice; legal review remains a public-release gate.
- **README.md, CONTRIBUTING.md, .github/SECURITY.md, .github/pull_request_template.md** — exact orientation and contribution contracts below.
- **.github/workflows/ci.yml, .github/workflows/security.yml, .github/dependabot.yml** — CI and update automation. Pin every third-party action to a full commit SHA and grant only contents: read unless a specific step requires otherwise.
- **testdata/fixtures/README.md** — all current/future fixtures must be synthetic. Canary names, addresses, emails, coordinates, and reflections are invented and documented as such; no copied production/user content.
- **docs/repository-settings.md** — maintainer checklist for GitHub secret scanning, push protection, Dependabot, branch protection, required checks, and restricted secrets. Repository settings that cannot be represented in code are explicit release gates, not claimed as completed by a workflow file.

## Public contracts and boundaries

- **README quickstart:** cp .env.example .env; fill local-only secrets; generate/trust development TLS as documented; docker compose up --build. Document mobile/ setup, SDK versions, emulator host networking, and all verification commands. Architecture and privacy sections link to docs/architecture.md and docs/privacy.md rather than duplicating drifting details.
- **Contributor workflow:** create a spec-linked issue/branch, make a small vertical change, use Conventional Commits, fill the PR template, and run relevant Go/Flutter/Compose checks. Every public contract or privacy change updates its spec, ADR when consequential, and affected docs in the same PR.
- **Security reporting:** .github/SECURITY.md directs reporters to private GitHub Security Advisories, prohibits public issues for unverified vulnerabilities, requests reproduction/impact without real user data, targets acknowledgement within 3 business days and triage within 10, and coordinates disclosure/credit with the reporter. It states supported versions and that no bug bounty is currently offered.
- **PR template:** requires linked spec/issue, behavior change, privacy/security impact, test evidence, docs updated, and confirmation that no secrets or real personal data were added.
- **CI pull_request/push contract:** checkout with persisted credentials disabled; install SDKs from go.mod and the pinned Flutter version file; run formatting, static analysis, unit/integration tests that do not need external services, docker compose config --quiet, secret scan, and dependency scan. Fork PRs receive no secrets and cannot write packages or repository settings.
- **Failure behavior:** any secret canary, vulnerable dependency above the project’s documented triage policy, formatting difference, or failed required check blocks merge. Security workflow errors fail closed and are visible; they never silently pass.

## Behavioral invariants and state transitions

1. A clean checkout contains no credential or private key. Generating local secrets/certificates creates only ignored files.
2. CI never prints environment secrets and uses masking plus least-privilege tokens. pull_request_target is forbidden for build/test workflows.
3. Real provider calls are excluded from normal CI. Fake providers and synthetic fixtures are deterministic.
4. A documentation claim about privacy, API shape, setup, or verification must have a corresponding implementation/test change or be explicitly marked as planned; released docs must not describe unimplemented behavior as available.
5. Dependency/action updates go through the same review and test path. Action SHAs and SDK versions are deliberately updated, not floating silently.
6. Security reports and any inadvertently committed real data are handled as sensitive; contributors must not reproduce them in issues, fixtures, or chat.

## UX and interaction nuances

N/A — this issue delivers repository automation and documentation, not an end-user interactive surface. Developer experience requirements are explicit quickstart ordering, copy-pasteable commands, useful failure messages, and links from README to API/privacy/contributor/security docs.

## Non-functional requirements and security

- Use GitHub-hosted or equivalently reproducible CI with pinned actions/SDKs, dependency caching, and timeout limits.
- Enable Gitleaks (or an equivalent full-history secret scanner), govulncheck for Go, OSV-Scanner for supported lockfiles, and Dependabot for github-actions, gomod, docker, and pub. Document triage SLA: critical/high exploitable findings block release; lower findings receive an owner and due date rather than being ignored.
- Protect main with required reviews/checks, no force pushes, and no bypass for automation. Production secrets use GitHub Environment protection and are never available to fork PRs.
- Apache-2.0 and third-party license texts must be present before public distribution. No code or dataset with incompatible/unknown provenance may be copied into the repository.
- Security docs avoid promising response/restoration times that maintainers cannot meet; targets are clearly labeled targets.

## Approach and alternatives

Choose code-enforced hygiene plus a documented repository-settings checklist. This covers both versionable controls and GitHub settings that a workflow cannot prove. Apache-2.0 is selected for a clear patent grant and corporate contributor familiarity; MIT was considered but provides less explicit patent protection. A license choice remains subject to the user’s approval and legal review before public release.

Alternatives rejected: relying only on .gitignore, running scanners only manually, using floating action tags, requiring real AI credentials in CI, or treating a public repository without a license as open source.

## Acceptance scenarios

- [ ] **Happy path:** given a clean checkout, when a contributor adds .env, a development private key, an Android keystore, and build output, then git status ignores every one while .env.example and public fixtures remain trackable.
- [ ] **Failure / security path:** given a synthetic canary credential in a PR, when security CI runs, then the job fails, does not print the full secret, and blocks merge.
- [ ] **Edge / permission case:** given a fork PR, when CI runs, then no production secret is exposed and the workflow has only read permissions.
- [ ] **Documentation path:** given a documentation-only PR, when the contributor follows the template, then setup/test/privacy claims link to current contracts and required docs checks are explicit.
- [ ] **Release edge case:** given a maintainer preparing public release, when they follow docs/repository-settings.md, then secret scanning/push protection, branch protection, Dependabot, license, and third-party notices each have verifiable evidence.
- [ ] **Failure / disclosure path:** given a simulated vulnerability report, when the SECURITY.md process is followed, then reporting stays private and no real user data is requested or published.

## Open questions and decisions log

| Question | Decision | Status |
| --- | --- | --- |
| Original-code license | Apache-2.0; legal review before public release | confirmed for this draft |
| Scanner stack | Gitleaks, govulncheck, OSV-Scanner, Dependabot; equivalent replacements require equivalent coverage | confirmed for this draft |
| Real credentials in CI | Never required for normal build/test | confirmed |
| Repository settings | Documented maintainer release gate where code cannot enforce them | confirmed |

No blocking questions remain.

## Subtasks

1. **[ ] 002-a — Hygiene, environment contract, and license foundation**
   - **Scope:** Freeze ignored credential/build patterns, publish placeholder-only environment names, synthetic-fixture policy, Apache-2.0 license, NOTICE, and third-party provenance.
   - **Touchpoints:** .gitignore, .env.example, LICENSE, NOTICE, testdata/fixtures/README.md, docs/third-party.md.
   - **Depends on:** None.
   - **Review checkpoint:** `yes (freezes repository secrets and shared environment contracts)`
   - **Done check:** git diff --check; temporary .env/key/keystore/build candidates are ignored; public template/fixture/license files remain trackable; Gitleaks reports no secrets.

2. **[ ] 002-b — Governance and orientation documentation**
   - **Scope:** Add README, contribution workflow, security reporting, PR contract, and maintainer repository-settings release checklist.
   - **Touchpoints:** README.md, CONTRIBUTING.md, .github/SECURITY.md, .github/pull_request_template.md, docs/repository-settings.md.
   - **Depends on:** 002-a.
   - **Review checkpoint:** `yes (public governance and security disclosure boundaries)`
   - **Done check:** all links resolve; setup and verification claims match current implementation; security targets are labeled targets; PR template requires spec, privacy, tests, docs, and no secrets/data.

3. **[ ] 002-c — Pinned CI and fail-closed security automation**
   - **Scope:** Add least-privilege CI, conditional Go/Flutter checks, Compose validation, Gitleaks full-history scanning, govulncheck, OSV-Scanner, and Dependabot.
   - **Touchpoints:** .github/workflows/ci.yml, .github/workflows/security.yml, .github/dependabot.yml.
   - **Depends on:** 002-a.
   - **Review checkpoint:** `yes (CI permissions and security-sensitive automation)`
   - **Done check:** actionlint, YAML parse, Gitleaks, govulncheck, ignore-canary checks, and Docker/Compose checks pass or accurately report unavailable prerequisites; no pull_request_target; no real credentials.

## Test plan

- **Unit / integration (engineer):** validate ignore rules with temporary canary files, parse workflow YAML, verify action SHAs/permissions, scan the repository with the selected secret/dependency tools, and test documentation links/commands in a clean environment.
- **Black-box contract (qa):** open a disposable PR containing synthetic secret/build-artifact canaries and verify expected blocks; inspect a fork run for token permissions and secret absence; follow README and SECURITY/CONTRIBUTING paths as a new contributor.
- **Browser / E2E:** N/A — no product UI. GitHub Actions and repository-settings checklists are verified in a disposable repository/project where permissions allow.
- **Commands after implementation:** git diff --check; actionlint; gitleaks detect --redact; govulncheck ./...; osv-scanner scan --lockfile paths defined in CI; docker compose config --quiet; Go/Flutter commands listed in README. These are required future verification, not commands run during authoring.

## Documentation impact

This issue creates the primary documentation surface. Later issues must update README quickstart/architecture, docs/api.md, docs/privacy.md, docs/architecture.md, docs/ai-evaluation.md, .env.example, and third-party notices whenever their contracts change. Remove placeholder orientation text rather than leaving stale drift.

## Rollout and rollback

Land hygiene and governance before product code. Enable required checks incrementally on a disposable PR, then protect main. Roll back a faulty workflow by reverting the workflow commit while retaining secret scanning and branch protection; never roll back by disabling secret detection or committing credentials. License replacement before public release requires maintainer/legal approval and a new decision record.
