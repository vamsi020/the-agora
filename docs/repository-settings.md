# Repository settings release checklist

This checklist is required because GitHub settings cannot all be proven from workflow files.

## Secret scanning and push protection

- [ ] Enable secret scanning for the repository.
- [ ] Enable push protection and record the activation date.
- [ ] Define an owner for alert triage.
- [ ] Test with a synthetic canary, redacting the value in evidence.

## Dependabot

- [ ] Enable Dependabot alerts and security updates.
- [ ] Confirm `.github/dependabot.yml` covers GitHub Actions, Go modules, Docker, and Pub.
- [ ] Record the maintainer responsible for weekly dependency triage.

## Branch protection for `main`

- [ ] Require pull requests and at least one approving review.
- [ ] Require CI and security status checks.
- [ ] Dismiss stale approvals when code changes.
- [ ] Require linear history if it matches project policy.
- [ ] Disable force pushes.
- [ ] Disallow bypasses for administrators and automation.
- [ ] Restrict direct pushes.

## Actions and environments

- [ ] Confirm actions are approved and third-party workflows use full commit SHAs.
- [ ] Configure production secrets only in a protected GitHub Environment.
- [ ] Confirm fork pull requests receive no secrets.
- [ ] Confirm workflow permissions remain `contents: read` unless a step explicitly requires more.
- [ ] Never enable `pull_request_target` for build/test workflows.

## Release gate evidence

Before public distribution, retain evidence for:

- Apache-2.0 `LICENSE` and `NOTICE` review;
- third-party provenance and font/license review;
- secret scan and push protection;
- branch protection screenshot/export;
- Dependabot enablement;
- required-check configuration;
- high/critical dependency triage policy;

If a setting is unavailable or cannot be proven, mark the release blocked; do not claim completion.
