// Flutter 3.50 retains material.dart while announcing its future replacement.
// ignore_for_file: deprecated_member_use
import 'package:agora_mobile/api/contracts.dart';
import 'package:agora_mobile/core/fake_adapters.dart';
import 'package:agora_mobile/core/ports.dart';
import 'package:agora_mobile/design/agora_design.dart';
import 'package:agora_mobile/features/onboarding/onboarding_controller.dart';
import 'package:agora_mobile/features/onboarding/region_catalog.dart';
import 'package:agora_mobile/features/settings/settings_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('region change requires future-only confirmation at 200%', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final storage = FakeSecureStorage(
      regionPreference: const StoredRegionPreference(
        regionCode: 'CA',
        catalogVersion: 1,
      ),
    );
    final onboarding = OnboardingController(
      storage: storage,
      location: FakeLocation(fix: const LocationFix(latitude: 0, longitude: 0)),
      api: SettingsApi(),
      catalogStore: RegionCatalogStore(bundle: TestAssetBundle()),
    );
    await onboarding.initialize();
    await tester.pumpWidget(
      MaterialApp(
        theme: agoraTheme(brightness: Brightness.light, reducedMotion: true),
        builder: (context, child) => MediaQuery(
          data: MediaQuery.of(
            context,
          ).copyWith(textScaler: const TextScaler.linear(2)),
          child: child!,
        ),
        home: SettingsScreen(
          onboarding: onboarding,
          location: FakeLocation(),
          api: SettingsApi(),
        ),
      ),
    );
    await tester.ensureVisible(find.byKey(const ValueKey('change-region-US')));
    await tester.tap(find.byKey(const ValueKey('change-region-US')));
    await tester.pump();
    expect(find.text(futureRegionConfirmation), findsNWidgets(2));
    expect(onboarding.selectedRegion!.code, 'CA');
    await tester.tap(find.byKey(const Key('confirm-region-change')));
    await tester.pump();
    expect(onboarding.selectedRegion!.code, 'US');
    expect(tester.takeException(), isNull);
  });

  testWidgets('approximate re-resolve is explicit and confirmed', (
    tester,
  ) async {
    final storage = FakeSecureStorage(
      regionPreference: const StoredRegionPreference(
        regionCode: 'CA',
        catalogVersion: 1,
      ),
    );
    final location = FakeLocation(
      fix: const LocationFix(latitude: 10, longitude: 20),
    );
    final onboarding = OnboardingController(
      storage: storage,
      location: FakeLocation(),
      api: SettingsApi(),
      catalogStore: RegionCatalogStore(bundle: TestAssetBundle()),
    );
    await onboarding.initialize();
    await tester.pumpWidget(
      MaterialApp(
        theme: agoraTheme(brightness: Brightness.light, reducedMotion: true),
        home: SettingsScreen(
          onboarding: onboarding,
          location: location,
          api: SettingsApi(),
        ),
      ),
    );
    expect(location.requestCount, 0);
    await tester.ensureVisible(find.byKey(const Key('reresolve-region')));
    await tester.tap(find.byKey(const Key('reresolve-region')));
    await tester.pump();
    expect(location.requestCount, 0);
    expect(find.text('Use approximate location again?'), findsOneWidget);
    await tester.tap(find.text('Continue'));
    await tester.pump();
    expect(location.requestCount, 1);
    expect(find.text(futureRegionConfirmation), findsNWidgets(2));
    expect(onboarding.selectedRegion!.code, 'CA');
  });
}

final class TestAssetBundle extends AssetBundle {
  @override
  Future<ByteData> load(String key) => throw UnimplementedError();

  @override
  Future<String> loadString(String key, {bool cache = true}) async => '''{
    "catalog_version": 1,
    "regions": [
      {"code": "CA", "name": "Canada"},
      {"code": "US", "name": "United States"}
    ]
  }''';
}

class SettingsApi implements AgoraApiPort {
  @override
  Future<ResolvedRegionDto> resolveRegion(
    double latitude,
    double longitude,
  ) async => const ResolvedRegionDto(regionCode: 'US', catalogVersion: 1);
  @override
  Future<RegionCatalogDto> getRegions() async => const RegionCatalogDto(
    catalogVersion: 1,
    regions: [
      RegionDto(code: 'CA', name: 'Canada'),
      RegionDto(code: 'US', name: 'United States'),
    ],
  );
  @override
  Future<AnonymousSessionDto> createAnonymousSession() =>
      throw UnimplementedError();
  @override
  Future<ReceiptDto> submit(
    SubmissionRequestDto request, {
    required String bearerToken,
  }) => throw UnimplementedError();
  @override
  Future<ReceiptDto> getReceipt(String submissionId) =>
      throw UnimplementedError();
}
