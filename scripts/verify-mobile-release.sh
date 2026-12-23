#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
flutter_bin="${FLUTTER_BIN:-flutter}"

cd "$repo_root/mobile"

"$flutter_bin" --version
"$flutter_bin" pub get
dart_bin="$(dirname "$flutter_bin")/cache/dart-sdk/bin/dart"
if [[ ! -x "$dart_bin" ]]; then
  dart_bin="$(command -v dart)"
fi
"$dart_bin" format --output=none --set-exit-if-changed .
"$flutter_bin" analyze
if [[ -n "${AGORA_GOLDEN_FLUTTER:-}" ]]; then
  "$flutter_bin" test --dart-define="AGORA_GOLDEN_FLUTTER=$AGORA_GOLDEN_FLUTTER"
else
  "$flutter_bin" test
fi

# The host public-flow suite is CI-safe; integration_test is the native-device gate.
"$flutter_bin" test test/integration_flows/public_flows_test.dart

if [[ "${RUN_NATIVE_INTEGRATION:-0}" == "1" ]]; then
  if ! "$flutter_bin" devices | grep -Eq 'android|ios'; then
    echo "RUN_NATIVE_INTEGRATION=1 requires a connected Android or iOS target" >&2
    exit 1
  fi
  "$flutter_bin" test integration_test/public_flows_test.dart
else
  echo "Native integration not run (no RUN_NATIVE_INTEGRATION=1); release sign-off remains blocked."
fi

# These known limitations are release-contract failures, not documentation-only warnings.
if grep -q 'No font binary is currently bundled' "$repo_root/docs/third-party.md"; then
  echo "Release blocked: approved Source Serif 4/Inter binaries and provenance are absent." >&2
  exit 2
fi
if grep -q 'two-country synthetic development fixture' "$repo_root/docs/third-party.md"; then
  echo "Release blocked: canonical server-derived region catalog is absent." >&2
  exit 2
fi
