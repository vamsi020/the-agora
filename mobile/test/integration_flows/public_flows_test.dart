// Flutter 3.50 retains material.dart while announcing its future replacement.
// ignore_for_file: deprecated_member_use
import 'dart:async';
import 'dart:convert';

import 'package:agora_mobile/api/agora_api_client.dart';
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
  testWidgets('manual onboarding through accepted public flow', (tester) async {
    final flow = await _start(tester);

    expect(flow.location.requestCount, 0);
    await tester.ensureVisible(find.text('Choose country manually'));
    await tester.tap(find.text('Choose country manually'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('country-search')), 'Can');
    await tester.pump();
    await tester.ensureVisible(find.byKey(const ValueKey('country-CA')));
    await tester.tap(find.byKey(const ValueKey('country-CA')));
    await tester.pumpAndSettle();

    await _submit(tester, 'A synthetic public-flow reflection.');

    expect(flow.api.submissions, hasLength(1));
    expect(flow.storage.pending, isNull);
    expect(find.textContaining('Reflection received'), findsOneWidget);
    expect(flow.protection.isProtected, isTrue);
  });

  testWidgets('ambiguous retry reuses exact UUID and payload', (tester) async {
    final flow = await _start(
      tester,
      regionStored: true,
      api: FlowApi()..submitErrors.add(TimeoutException('lost response')),
    );
    await _submit(tester, '  Synthetic\r\nrepeat payload.  ');

    expect(flow.api.submissions, hasLength(1));
    final first = List<int>.from(flow.api.submissions.single);
    final firstPending = flow.storage.pending;
    expect(find.text('Submission status is unknown'), findsOneWidget);

    await tester.tap(find.byKey(const Key('retry-submission')));
    await tester.pumpAndSettle();

    expect(flow.api.submissions, hasLength(2));
    expect(flow.api.submissions.last, first);
    expect(flow.storage.submissionIds.first, firstPending);
    expect(find.textContaining('Reflection received'), findsOneWidget);
  });

  testWidgets('unknown process receipt recovers without draft data', (
    tester,
  ) async {
    final id = '00000000-0000-4000-8000-000000000020';
    final api = FlowApi(receipt: accepted(id));
    final flow = await _start(
      tester,
      regionStored: true,
      pending: id,
      api: api,
    );

    expect(api.receiptIds, [id]);
    expect(flow.storage.pending, isNull);
    expect(find.textContaining('Reflection received'), findsOneWidget);
    expect(find.byKey(const Key('reflection-field')), findsNothing);
  });

  testWidgets('confirmed 404 refreshes catalog with a NEW UUID', (
    tester,
  ) async {
    final stale = const AgoraApiException(
      statusCode: 409,
      problem: ProblemDto(
        type: 'urn:test',
        title: 'Catalog stale',
        status: 409,
        detail: 'Refresh the region catalog.',
        code: 'REGION_CATALOG_STALE',
        instance: 'test',
      ),
    );
    final flow = await _start(
      tester,
      regionStored: true,
      api: FlowApi()
        ..submitErrors.add(stale)
        ..receiptError = const AgoraApiException(statusCode: 404)
        ..catalogVersion = 2,
    );
    await _submit(tester, 'Synthetic refreshed-catalog reflection.');

    expect(flow.api.submissions, hasLength(2));
    final original =
        jsonDecode(utf8.decode(flow.api.submissions.first))
            as Map<String, Object?>;
    final refreshed =
        jsonDecode(utf8.decode(flow.api.submissions.last))
            as Map<String, Object?>;
    expect(refreshed['submission_id'], isNot(original['submission_id']));
    expect(refreshed['text'], original['text']);
    expect(refreshed['region_catalog_version'], 2);
    expect(flow.api.receiptIds, [original['submission_id']]);
  });

  testWidgets('settings changes require confirmation and preserve receipt', (
    tester,
  ) async {
    final flow = await _start(tester, regionStored: true);
    await tester.tap(find.text('Settings'));
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.byKey(const ValueKey('change-region-US')));
    await tester.tap(find.byKey(const ValueKey('change-region-US')));
    await tester.pump();
    expect(flow.storage.region?.regionCode, 'CA');

    await tester.tap(find.byKey(const Key('confirm-region-change')));
    await tester.pumpAndSettle();

    expect(flow.storage.region?.regionCode, 'US');
    await tester.tap(find.text('Write'));
    await tester.pumpAndSettle();
    expect(find.textContaining('United States'), findsOneWidget);
  });
}

Future<Flow> _start(
  WidgetTester tester, {
  bool regionStored = false,
  String? pending,
  FlowApi? api,
}) async {
  final storage = FlowStorage(
    region: regionStored
        ? const StoredRegionPreference(regionCode: 'CA', catalogVersion: 1)
        : null,
    pending: pending,
  );
  final location = FakeLocation();
  final protection = FakeScreenProtection();
  final flowApi = api ?? FlowApi();
  final onboarding = OnboardingController(
    storage: storage,
    location: location,
    api: flowApi,
    catalogStore: RegionCatalogStore(bundle: FlowBundle()),
  );
  await tester.pumpWidget(
    AgoraScaffold(
      config: AgoraConfig.explicit('https://127.0.0.1:8443'),
      controller: onboarding,
      storage: storage,
      api: flowApi,
      screenProtection: protection,
      initialize: true,
    ),
  );
  await tester.pumpAndSettle();
  return Flow(storage, location, flowApi, protection);
}

Future<void> _submit(WidgetTester tester, String text) async {
  await tester.enterText(find.byKey(const Key('reflection-field')), text);
  await tester.ensureVisible(find.byKey(const Key('review-reflection')));
  await tester.tap(find.byKey(const Key('review-reflection')));
  await tester.pumpAndSettle();
  await tester.tap(find.byKey(const Key('submit-reflection')));
  await tester.pumpAndSettle();
}

class Flow {
  Flow(this.storage, this.location, this.api, this.protection);
  final FlowStorage storage;
  final FakeLocation location;
  final FlowApi api;
  final FakeScreenProtection protection;
}

class FlowStorage implements SecureStoragePort {
  FlowStorage({this.region, this.pending});
  StoredRegionPreference? region;
  String? pending;
  final submissionIds = <String>[];

  @override
  Future<StoredRegionPreference?> getRegionPreference() async => region;
  @override
  Future<void> setRegionPreference(StoredRegionPreference value) async =>
      region = value;
  @override
  Future<void> clearRegionPreference() async => region = null;
  @override
  Future<String?> getPendingReceipt() async => pending;
  @override
  Future<void> setPendingReceipt(String id) async {
    submissionIds.add(id);
    pending = id;
  }

  @override
  Future<void> clearPendingReceipt() async => pending = null;
}

class FlowApi implements FrozenSubmissionApiPort {
  FlowApi({this.receipt});

  ReceiptDto? receipt;
  Object? receiptError;
  int catalogVersion = 1;
  final submitErrors = <Object>[];
  final submissions = <List<int>>[];
  final receiptIds = <String>[];
  int sessionCalls = 0;

  @override
  Future<RegionCatalogDto> getRegions() async => RegionCatalogDto(
    catalogVersion: catalogVersion,
    regions: const [
      RegionDto(code: 'CA', name: 'Canada'),
      RegionDto(code: 'US', name: 'United States'),
    ],
  );

  @override
  Future<ResolvedRegionDto> resolveRegion(double latitude, double longitude) =>
      throw UnimplementedError();

  @override
  Future<AnonymousSessionDto> createAnonymousSession() async {
    sessionCalls++;
    return AnonymousSessionDto(
      token: 'memory-only-token',
      expiresAt: DateTime.utc(2035),
      weekStart: DateTime.utc(2030, 1, 7),
    );
  }

  @override
  Future<ReceiptDto> submitSnapshot({
    required List<int> requestBytes,
    required String bearerToken,
  }) async {
    submissions.add(List<int>.from(requestBytes));
    if (submitErrors.isNotEmpty) throw submitErrors.removeAt(0);
    final requestId =
        (jsonDecode(utf8.decode(requestBytes))
                as Map<String, Object?>)['submission_id']
            as String;
    return receipt ?? accepted(requestId);
  }

  @override
  Future<ReceiptDto> submit(
    SubmissionRequestDto request, {
    required String bearerToken,
  }) => throw UnimplementedError();

  @override
  Future<ReceiptDto> getReceipt(String submissionId) async {
    receiptIds.add(submissionId);
    if (receiptError != null) throw receiptError!;
    return receipt ?? accepted(submissionId);
  }
}

ReceiptDto accepted(String id) => ReceiptDto(
  submissionId: id,
  weekStart: DateTime.utc(2030, 1, 7),
  status: ReceiptStatus.accepted,
);

class FlowBundle extends AssetBundle {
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
