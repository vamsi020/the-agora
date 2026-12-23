// ignore_for_file: deprecated_member_use
import 'dart:async';
import 'dart:convert';

import 'package:agora_mobile/api/agora_api_client.dart';
import 'package:agora_mobile/api/contracts.dart';
import 'package:agora_mobile/core/fake_adapters.dart';
import 'package:agora_mobile/core/ports.dart';
import 'package:agora_mobile/design/agora_design.dart';
import 'package:agora_mobile/features/write/write_controller.dart';
import 'package:agora_mobile/features/write/write_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  for (final scale in [1.0, 2.0]) {
    for (final brightness in Brightness.values) {
      testWidgets(
        '$brightness Write at ${scale.toStringAsFixed(0)}00% is operable',
        (tester) async {
          await tester.binding.setSurfaceSize(const Size(320, 640));
          addTearDown(() => tester.binding.setSurfaceSize(null));
          final protection = FakeScreenProtection();
          final harness = ScreenHarness(protection: protection);
          await tester.pumpWidget(_app(harness, brightness, scale));
          await tester.pump();
          expect(tester.takeException(), isNull);
          expect(protection.isProtected, isTrue);
          expect(find.byKey(const Key('character-counter')), findsNothing);

          await tester.enterText(
            find.byKey(const Key('reflection-field')),
            'private synthetic draft',
          );
          await tester.pump();
          final handle = tester.ensureSemantics();
          final semantics = tester.getSemantics(
            find.byKey(const Key('reflection-field')),
          );
          expect(semantics.label, isNot(contains('private synthetic draft')));
          expect(semantics.hint, contains('kept in memory only'));
          handle.dispose();

          await tester.ensureVisible(
            find.byKey(const Key('review-reflection')),
          );
          final review = tester.getRect(
            find.byKey(const Key('review-reflection')),
          );
          expect(review.height, greaterThanOrEqualTo(48));
          await tester.tap(find.byKey(const Key('review-reflection')));
          await tester.pump();
          expect(
            find.text('This cannot be edited or deleted.'),
            findsOneWidget,
          );
          expect(find.byKey(const Key('submit-reflection')), findsOneWidget);
          expect(tester.takeException(), isNull);
        },
      );
    }
  }

  testWidgets('accepted state offers a functional Write another action', (
    tester,
  ) async {
    final harness = ScreenHarness();
    await tester.pumpWidget(_app(harness, Brightness.light, 1));
    await tester.pump();
    await _reviewAndSubmit(tester);
    expect(find.textContaining('Reflection received'), findsOneWidget);
    expect(harness.controller.draft, isEmpty);

    await tester.tap(find.byKey(const Key('write-another')));
    await tester.pump();

    expect(harness.controller.phase, WritePhase.editing);
    expect(find.byKey(const Key('reflection-field')), findsOneWidget);
    expect(harness.storage.getPendingReceipt(), completion(isNull));
  });

  testWidgets('exhausted 401 exposes functional recovery actions', (
    tester,
  ) async {
    final api = WidgetApi()
      ..submitError = const AgoraApiException(statusCode: 401);
    final harness = ScreenHarness(api: api);
    await tester.pumpWidget(_app(harness, Brightness.light, 1));
    await tester.pump();
    await _reviewAndSubmit(tester);

    expect(find.byKey(const Key('retry-submission')), findsOneWidget);
    expect(find.byKey(const Key('check-status')), findsOneWidget);
    expect(harness.controller.phase, WritePhase.statusUnknown);

    api.submitError = null;
    await tester.tap(find.byKey(const Key('retry-submission')));
    await tester.pump();
    expect(api.submissions, hasLength(2));
    expect(harness.controller.phase, WritePhase.accepted);
  });

  testWidgets('second stale catalog remains safely reconcilable', (
    tester,
  ) async {
    final stale = const AgoraApiException(
      statusCode: 409,
      problem: ProblemDto(
        type: 'urn:test',
        title: 'stale',
        status: 409,
        detail: 'stale',
        code: 'REGION_CATALOG_STALE',
        instance: 'test',
      ),
    );
    final api = WidgetApi()
      ..submitErrors = [stale, stale, const AgoraApiException(statusCode: 503)]
      ..receiptError = const AgoraApiException(statusCode: 404)
      ..catalogVersion = 2;
    final harness = ScreenHarness(api: api);
    await tester.pumpWidget(_app(harness, Brightness.light, 1));
    await tester.pump();
    await _reviewAndSubmit(tester);
    expect(harness.controller.phase, WritePhase.statusUnknown);
    expect(api.submissions, hasLength(2));
    final first =
        jsonDecode(utf8.decode(api.submissions.first)) as Map<String, Object?>;
    final refreshed =
        jsonDecode(utf8.decode(api.submissions.last)) as Map<String, Object?>;
    expect(refreshed['submission_id'], isNot(first['submission_id']));

    await tester.tap(find.byKey(const Key('retry-submission')));
    await tester.pump();

    expect(api.submissions, hasLength(3));
    expect(harness.controller.phase, WritePhase.statusUnknown);
    expect(find.byKey(const Key('retry-submission')), findsOneWidget);
    expect(find.byKey(const Key('check-status')), findsOneWidget);
  });

  testWidgets('screen protection failure fails closed and retries safely', (
    tester,
  ) async {
    final protection = FailingThenProtectingScreenProtection();
    final harness = ScreenHarness(protection: protection);

    await tester.pumpWidget(_app(harness, Brightness.light, 1));
    await tester.pump();
    await tester.pump();

    expect(find.text('This screen is not protected'), findsOneWidget);
    expect(find.byKey(const Key('reflection-field')), findsNothing);
    expect(find.byKey(const Key('retry-screen-protection')), findsOneWidget);

    await tester.tap(find.byKey(const Key('retry-screen-protection')));
    await tester.pump();

    expect(find.byKey(const Key('reflection-field')), findsOneWidget);
    expect(protection.protectCalls, 2);
  });

  testWidgets('counter appears only in final 100 code points', (tester) async {
    final harness = ScreenHarness();
    await tester.pumpWidget(_app(harness, Brightness.light, 1));
    await tester.pump();
    await tester.enterText(
      find.byKey(const Key('reflection-field')),
      'a' * 1900,
    );
    await tester.pump();
    expect(find.byKey(const Key('character-counter')), findsNothing);
    await tester.enterText(
      find.byKey(const Key('reflection-field')),
      'a' * 1901,
    );
    await tester.pump();
    expect(find.text('1901 / 2,000'), findsOneWidget);
  });

  testWidgets('unknown state exposes Retry and Check status only', (
    tester,
  ) async {
    final api = WidgetApi()
      ..submitError = const AgoraApiException(statusCode: 503);
    final harness = ScreenHarness(api: api);
    await tester.pumpWidget(_app(harness, Brightness.light, 1));
    await tester.pump();
    await _reviewAndSubmit(tester);
    expect(find.byKey(const Key('retry-submission')), findsOneWidget);
    expect(find.byKey(const Key('check-status')), findsOneWidget);
    expect(find.byKey(const Key('reflection-field')), findsNothing);
    expect(api.submissions, hasLength(1));
    api.submitError = null;

    await tester.tap(find.byKey(const Key('retry-submission')));
    await tester.pump();
    expect(api.submissions, hasLength(2));
  });

  testWidgets(
    'submitting state disables duplicate tap and clears screen protection',
    (tester) async {
      final gate = neverCompletingGate();
      final api = WidgetApi()..submitGate = gate;
      final protection = FakeScreenProtection();
      final harness = ScreenHarness(api: api, protection: protection);
      await tester.pumpWidget(_app(harness, Brightness.light, 1));
      await tester.pump();
      await _reviewAndSubmit(tester);
      expect(find.text('Sending reflection'), findsOneWidget);
      expect(find.byKey(const Key('submit-reflection')), findsNothing);
      expect(api.submissions, hasLength(1));

      gate.complete();
      await tester.pump();
      await tester.pumpWidget(const SizedBox());
      expect(protection.isProtected, isFalse);
    },
  );
}

Future<void> _reviewAndSubmit(WidgetTester tester) async {
  await tester.enterText(
    find.byKey(const Key('reflection-field')),
    'Synthetic widget reflection.',
  );
  await tester.ensureVisible(find.byKey(const Key('review-reflection')));
  await tester.tap(find.byKey(const Key('review-reflection')));
  await tester.pump();
  await tester.tap(find.byKey(const Key('submit-reflection')));
  await tester.pump();
}

Widget _app(ScreenHarness harness, Brightness brightness, double scale) =>
    MaterialApp(
      theme: agoraTheme(brightness: brightness, reducedMotion: true),
      builder: (context, child) => MediaQuery(
        data: MediaQuery.of(
          context,
        ).copyWith(textScaler: TextScaler.linear(scale)),
        child: child!,
      ),
      home: WriteScreen(
        controller: harness.controller,
        screenProtection: harness.protection,
      ),
    );

final class ScreenHarness {
  ScreenHarness({WidgetApi? api, ScreenProtectionPort? protection})
    : api = api ?? WidgetApi(),
      protection = protection ?? FakeScreenProtection(),
      storage = FakeSecureStorage();

  final WidgetApi api;
  final ScreenProtectionPort protection;
  final FakeSecureStorage storage;
  late final WriteController controller = WriteController(
    storage: storage,
    api: api,
    region: const RegionDto(code: 'CA', name: 'Canada'),
    catalogVersion: 1,
    uuidGenerator: WidgetUuid(),
  );
}

final class WidgetUuid implements SubmissionUuidGenerator {
  int calls = 0;

  @override
  String generate() =>
      '00000000-0000-4000-8000-${(++calls).toString().padLeft(12, '0')}';
}

Completer<void> neverCompletingGate() => Completer<void>();

final class WidgetApi implements FrozenSubmissionApiPort {
  Object? submitError;
  Object? receiptError;
  int catalogVersion = 1;
  List<Object?> submitErrors = <Object?>[];
  Completer<void>? submitGate;
  final submissions = <List<int>>[];

  @override
  Future<AnonymousSessionDto> createAnonymousSession() async =>
      AnonymousSessionDto(
        token: 'memory-only-token',
        expiresAt: DateTime.utc(2035),
        weekStart: DateTime.utc(2030, 1, 7),
      );

  @override
  Future<ReceiptDto> submitSnapshot({
    required List<int> requestBytes,
    required String bearerToken,
  }) async {
    submissions.add(List<int>.from(requestBytes));
    await submitGate?.future;
    if (submitErrors.isNotEmpty) {
      final error = submitErrors.removeAt(0);
      if (error != null) throw error;
    } else if (submitError != null) {
      throw submitError!;
    }
    final requestId =
        (jsonDecode(utf8.decode(requestBytes))
                as Map<String, Object?>)['submission_id']
            as String;
    return _receipt(requestId);
  }

  @override
  Future<ReceiptDto> submit(
    SubmissionRequestDto request, {
    required String bearerToken,
  }) => throw UnimplementedError();

  @override
  Future<ReceiptDto> getReceipt(String submissionId) async {
    if (receiptError != null) throw receiptError!;
    return _receipt(submissionId);
  }

  @override
  Future<RegionCatalogDto> getRegions() async => RegionCatalogDto(
    catalogVersion: catalogVersion,
    regions: const [RegionDto(code: 'CA', name: 'Canada')],
  );
  @override
  Future<ResolvedRegionDto> resolveRegion(double latitude, double longitude) =>
      throw UnimplementedError();
}

final class FailingThenProtectingScreenProtection
    implements ScreenProtectionPort {
  int protectCalls = 0;

  @override
  Future<void> protectSensitiveSurface() async {
    protectCalls++;
    if (protectCalls == 1) throw StateError('native protection unavailable');
  }

  @override
  Future<void> clearProtection() async {}
}

ReceiptDto _receipt(String submissionId) => ReceiptDto(
  submissionId: submissionId,
  weekStart: DateTime.utc(2030, 1, 7),
  status: ReceiptStatus.accepted,
);
