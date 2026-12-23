// Flutter 3.50 retains material.dart while announcing its future replacement.
// ignore_for_file: deprecated_member_use
import 'dart:async';

import 'package:agora_mobile/api/contracts.dart';
import 'package:agora_mobile/config/agora_config.dart';
import 'package:agora_mobile/core/fake_adapters.dart';
import 'package:agora_mobile/core/ports.dart';
import 'package:agora_mobile/features/onboarding/onboarding_controller.dart';
import 'package:agora_mobile/features/onboarding/region_catalog.dart';
import 'package:agora_mobile/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('launch gates Write and navigation during pending recovery', (
    tester,
  ) async {
    final receiptGate = Completer<ReceiptDto>();
    final api = GateApi(receiptGate.future);
    final storage = FakeSecureStorage(
      regionPreference: const StoredRegionPreference(
        regionCode: 'CA',
        catalogVersion: 1,
      ),
      pendingReceipt: '00000000-0000-4000-8000-000000000020',
    );
    final onboarding = OnboardingController(
      storage: storage,
      location: FakeLocation(),
      api: api,
      catalogStore: RegionCatalogStore(bundle: TestBundle()),
    );

    await tester.pumpWidget(
      AgoraScaffold(
        config: AgoraConfig.explicit('https://127.0.0.1:8443'),
        controller: onboarding,
        storage: storage,
        api: api,
        screenProtection: FakeScreenProtection(),
        initialize: true,
      ),
    );
    await tester.pump();

    expect(find.text('Checking previous receipt'), findsOneWidget);
    expect(find.text('Write'), findsNothing);
    expect(find.text('Settings'), findsNothing);
    expect(find.byType(NavigationBar), findsNothing);

    receiptGate.complete(
      ReceiptDto(
        submissionId: '00000000-0000-4000-8000-000000000020',
        weekStart: DateTime.utc(2031, 2, 3),
        status: ReceiptStatus.accepted,
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byType(NavigationBar), findsOneWidget);
    expect(find.textContaining('Reflection received'), findsOneWidget);
    expect(find.text('View Pulse'), findsNothing);
    expect(find.text('Write another'), findsOneWidget);
  });
}

final class TestBundle extends AssetBundle {
  @override
  Future<ByteData> load(String key) => throw UnimplementedError();

  @override
  Future<String> loadString(String key, {bool cache = true}) async => '''{
    "catalog_version": 1,
    "regions": [{"code": "CA", "name": "Canada"}]
  }''';
}

final class GateApi implements FrozenSubmissionApiPort {
  GateApi(this.receipt);
  final Future<ReceiptDto> receipt;

  @override
  Future<ReceiptDto> getReceipt(String submissionId) => receipt;
  @override
  Future<RegionCatalogDto> getRegions() async => const RegionCatalogDto(
    catalogVersion: 1,
    regions: [RegionDto(code: 'CA', name: 'Canada')],
  );
  @override
  Future<ResolvedRegionDto> resolveRegion(double latitude, double longitude) =>
      throw UnimplementedError();
  @override
  Future<AnonymousSessionDto> createAnonymousSession() =>
      throw UnimplementedError();
  @override
  Future<ReceiptDto> submit(
    SubmissionRequestDto request, {
    required String bearerToken,
  }) => throw UnimplementedError();
  @override
  Future<ReceiptDto> submitSnapshot({
    required List<int> requestBytes,
    required String bearerToken,
  }) => throw UnimplementedError();
}
