import 'package:agora_mobile/api/contracts.dart';
import 'package:agora_mobile/api/agora_api_client.dart';
import 'package:agora_mobile/core/fake_adapters.dart';
import 'package:agora_mobile/core/platform_adapters.dart';
import 'package:agora_mobile/core/ports.dart';
import 'package:agora_mobile/features/onboarding/onboarding_controller.dart';
import 'package:agora_mobile/features/onboarding/region_catalog.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

import 'fixtures.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  const offline = RegionCatalogDto(
    catalogVersion: 1,
    regions: [
      RegionDto(code: 'CA', name: 'Canada'),
      RegionDto(code: 'US', name: 'United States'),
    ],
  );

  group('OnboardingController', () {
    test('startup never requests approximate location', () async {
      final location = FakeLocation(
        fix: const LocationFix(latitude: 1, longitude: 2),
      );
      final controller = _controller(location: location, api: _FakeApi());

      await controller.initialize();

      expect(controller.step, OnboardingStep.welcome);
      expect(location.requestCount, 0);
      controller.dispose();
    });

    test('stored region restores without permission', () async {
      const stored = StoredRegionPreference(
        regionCode: 'CA',
        catalogVersion: 1,
      );
      final storage = FakeSecureStorage(regionPreference: stored);
      final location = FakeLocation(
        fix: const LocationFix(latitude: 1, longitude: 2),
      );
      final controller = _controller(
        storage: storage,
        location: location,
        api: _FakeApi(),
      );

      await controller.initialize();

      expect(controller.step, OnboardingStep.ready);
      expect(controller.selectedRegion?.code, 'CA');
      expect(location.requestCount, 0);
      controller.dispose();
    });

    test('rationale precedes one explicit coarse request', () async {
      final location = FakeLocation(
        fix: const LocationFix(latitude: 1, longitude: 2),
      );
      final storage = FakeSecureStorage();
      final controller = _controller(
        storage: storage,
        location: location,
        api: _FakeApi(),
      );
      await controller.initialize();

      controller.chooseApproximateLocation();
      expect(controller.step, OnboardingStep.rationale);
      expect(location.requestCount, 0);

      await controller.confirmApproximateLocation();

      expect(location.requestCount, 1);
      expect(controller.step, OnboardingStep.ready);
      expect((await storage.getRegionPreference())!.regionCode, 'CA');
      expect((await storage.getRegionPreference())!.catalogVersion, 1);
      controller.confirmApproximateLocation();
      expect(location.requestCount, 1);
      controller.dispose();
    });

    for (final error in <Object>[
      const PlatformAdapterException('permission_denied', 'denied'),
      const PlatformAdapterException('location_timeout', 'timeout'),
      const SocketLikeFailure(),
    ]) {
      test('${error.runtimeType} falls back to manual country', () async {
        final location = FakeLocation(error: error);
        final controller = _controller(location: location, api: _FakeApi());
        await controller.initialize();
        controller.chooseApproximateLocation();

        await controller.confirmApproximateLocation();

        expect(controller.step, OnboardingStep.manual);
        expect(controller.notice, manualFallbackMessage);
        expect(location.requestCount, 1);
        controller.dispose();
      });
    }

    for (final status in <int>[404, 409, 429, 503]) {
      test('$status resolver response falls back to manual country', () async {
        final controller = _controller(
          location: FakeLocation(
            fix: const LocationFix(latitude: 1, longitude: 2),
          ),
          api: _FakeApi(resolveError: AgoraApiException(statusCode: status)),
        );
        await controller.initialize();
        controller.chooseApproximateLocation();

        await controller.confirmApproximateLocation();

        expect(controller.step, OnboardingStep.manual);
        expect(controller.notice, manualFallbackMessage);
        controller.dispose();
      });
    }

    test('newer online catalog validates resolved region', () async {
      final controller = _controller(
        api: _FakeApi(
          regions: const RegionCatalogDto(
            catalogVersion: 2,
            regions: [RegionDto(code: 'GB', name: 'United Kingdom')],
          ),
          resolved: const ResolvedRegionDto(
            regionCode: 'GB',
            catalogVersion: 2,
          ),
        ),
      );
      await controller.initialize();
      await Future<void>.delayed(Duration.zero);
      controller.chooseApproximateLocation();

      await controller.confirmApproximateLocation();

      expect(controller.step, OnboardingStep.ready);
      expect(controller.preference?.catalogVersion, 2);
      expect(controller.preference?.regionCode, 'GB');
      controller.dispose();
    });

    test('background refresh removes a stale selected region', () async {
      final storage = FakeSecureStorage(
        regionPreference: const StoredRegionPreference(
          regionCode: 'CA',
          catalogVersion: 1,
        ),
      );
      final api = _FakeApi(
        regions: const RegionCatalogDto(
          catalogVersion: 2,
          regions: [RegionDto(code: 'US', name: 'United States')],
        ),
      );
      final controller = _controller(storage: storage, api: api);

      await controller.initialize();
      await Future<void>.delayed(Duration.zero);

      expect(controller.step, OnboardingStep.manual);
      expect(controller.selectedRegion, isNull);
      expect(controller.preference, isNull);
      expect(controller.notice, manualFallbackMessage);
      expect(await storage.getRegionPreference(), isNotNull);
      controller.dispose();
    });

    test('background refresh persists only a valid newer version', () async {
      final storage = FakeSecureStorage(
        regionPreference: const StoredRegionPreference(
          regionCode: 'CA',
          catalogVersion: 1,
        ),
      );
      final controller = _controller(
        storage: storage,
        api: _FakeApi(
          regions: const RegionCatalogDto(
            catalogVersion: 2,
            regions: [RegionDto(code: 'CA', name: 'Canada')],
          ),
        ),
      );

      await controller.initialize();
      await Future<void>.delayed(Duration.zero);

      final stored = await storage.getRegionPreference();
      expect(stored?.regionCode, 'CA');
      expect(stored?.catalogVersion, 2);
      expect(controller.step, OnboardingStep.ready);
      controller.dispose();
    });

    test(
      'manual search and selection use the bundled offline catalog',
      () async {
        final storage = FakeSecureStorage();
        final controller = _controller(
          storage: storage,
          api: _FakeApi(regionsError: StateError('offline')),
        );
        await controller.initialize();
        controller.chooseManualCountry();
        controller.search('can');
        expect(controller.filteredRegions.map((region) => region.code), ['CA']);

        await controller.selectRegion(controller.filteredRegions.single);

        expect(controller.step, OnboardingStep.ready);
        expect((await storage.getRegionPreference())!.regionCode, 'CA');
        controller.dispose();
      },
    );

    test(
      'storage write failure is safe and has no insecure fallback',
      () async {
        final storage = _FailingStorage();
        final controller = _controller(storage: storage, api: _FakeApi());
        await controller.initialize();
        controller.chooseManualCountry();

        await controller.selectRegion(offline.regions.first);

        expect(controller.step, OnboardingStep.unavailable);
        expect(controller.preference, isNull);
        expect(storage.writes, 1);
        expect(storage.untypedWrites, 0);
        controller.dispose();
      },
    );
  });

  group('RegionCatalogStore', () {
    test(
      'bundled asset contains only version/code/name with deterministic order',
      () async {
        final source = await rootBundle.loadString(bundledRegionCatalogAsset);
        final catalog = RegionCatalogDto.fromJson(fixture('regions'));
        expect(source.contains('geometry'), isFalse);
        expect(source.contains('latitude'), isFalse);
        expect(catalog.regions.map((region) => region.name), [
          'Canada',
          'United States',
        ]);
      },
    );
  });
}

OnboardingController _controller({
  SecureStoragePort? storage,
  LocationPort? location,
  required AgoraApiPort api,
}) => OnboardingController(
  storage: storage ?? FakeSecureStorage(),
  location:
      location ??
      FakeLocation(fix: const LocationFix(latitude: 1, longitude: 2)),
  api: api,
  catalogStore: RegionCatalogStore(bundle: TestAssetBundle()),
);

final class TestAssetBundle extends AssetBundle {
  @override
  Future<ByteData> load(String key) async {
    throw UnimplementedError();
  }

  @override
  Future<String> loadString(String key, {bool cache = true}) async => '''{
    "catalog_version": 1,
    "regions": [
      {"code": "CA", "name": "Canada"},
      {"code": "US", "name": "United States"}
    ]
  }''';
}

final class _FakeApi implements AgoraApiPort {
  _FakeApi({this.resolveError, this.regionsError, this.regions, this.resolved});

  final Object? resolveError;
  final Object? regionsError;
  final RegionCatalogDto? regions;
  final ResolvedRegionDto? resolved;

  @override
  Future<RegionCatalogDto> getRegions() async {
    if (regionsError != null) throw resolveOr(regionsError!);
    return regions ?? RegionCatalogDto.fromJson(fixture('regions'));
  }

  @override
  Future<ResolvedRegionDto> resolveRegion(
    double latitude,
    double longitude,
  ) async {
    if (resolveError != null) throw resolveOr(resolveError!);
    return resolved ?? ResolvedRegionDto.fromJson(fixture('resolved_region'));
  }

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

Object resolveOr(Object value) => value;

final class _FailingStorage implements SecureStoragePort {
  int writes = 0;
  int untypedWrites = 0;

  @override
  Future<StoredRegionPreference?> getRegionPreference() async => null;
  @override
  Future<void> setRegionPreference(StoredRegionPreference preference) async {
    writes++;
    throw StateError('secure store failed');
  }

  @override
  Future<void> clearRegionPreference() async {}
  @override
  Future<String?> getPendingReceipt() async => null;
  @override
  Future<void> setPendingReceipt(String submissionId) async {}
  @override
  Future<void> clearPendingReceipt() async {}
}

final class SocketLikeFailure implements Exception {
  const SocketLikeFailure();
}
