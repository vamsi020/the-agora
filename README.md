# Agora

Agora is an open-source, privacy-first civic reflection application. Citizens submit one free-text reflection per UTC week and receive macro-level community pulse snapshots. Individual reflections are not published in a public feed.

## Project status

The MVP specifications are approved and implementation is in progress. Do not interpret placeholder documentation or architecture plans as available runtime features.

## Quickstart (planned foundation; implementation pending)

The product stack is not implemented yet. Do not run the Compose command below until `compose.yaml`, migrations, and the API/worker entries exist.

### Prerequisites

- Go as pinned by `go.mod` (the module is added in the implementation specs)
- Docker with Compose
- Flutter stable version pinned by `.fvmrc` or `.flutter-version` in later implementation
- A local TLS certificate for HTTPS development

1. Copy the documented environment template:

   ```sh
   cp .env.example .env
   ```

2. Fill local-only secrets in `.env`. Never commit it.

3. Generate a local development certificate and place it under `dev-certs/`, which is ignored:

   ```sh
   mkdir -p dev-certs
   openssl req -x509 -newkey rsa:2048 -nodes -days 30 \
     -keyout dev-certs/localhost.key -out dev-certs/localhost.crt \
     -subj '/CN=localhost'
   ```

4. Once issue #3 has implemented the Compose stack, start it:

   ```sh
   docker compose up --build
   ```

The mobile app may use an emulator host address that differs by platform. Later implementation documentation will provide exact iOS and Android networking commands.

## Architecture and privacy

- Architecture: `docs/architecture.md` (created by implementation specs)
- Privacy and data handling: `docs/privacy.md` (created by implementation specs)
- API: `docs/api.md` (created by implementation specs)
- AI evaluation: `docs/ai-evaluation.md` (created by implementation specs)

The repository currently contains no product runtime. Planned behavior must not be presented as released behavior.

## Verification

Run relevant checks from the issue branch:

```sh
git diff --check
docker compose config --quiet  # once compose.yaml exists

gitleaks detect --source . --redact --no-banner
govulncheck ./...
osv-scanner scan --lockfile go.mod

go test ./...
go fmt ./...
```

Flutter commands are required when `mobile/` exists:

```sh
cd mobile
flutter pub get
flutter analyze
dart format --set-exit-if-changed lib test
flutter test
```

## Contributing

Read `CONTRIBUTING.md`. Create a spec-linked issue and branch, keep changes vertically scoped, use Conventional Commits, and fill the pull request template. Public contracts and privacy behavior require synchronized spec and documentation updates.

## Security

Report vulnerabilities through `.github/SECURITY.md`. Do not open public issues for unverified vulnerabilities or include real user data in reports.

## License

Apache License 2.0. Third-party provenance is recorded in `docs/third-party.md`. Apache-2.0 remains subject to legal review before public release.
