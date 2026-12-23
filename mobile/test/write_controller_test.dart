import 'dart:async';
import 'dart:convert';

import 'package:agora_mobile/api/agora_api_client.dart';
import 'package:agora_mobile/api/contracts.dart';
import 'package:agora_mobile/core/ports.dart';
import 'package:agora_mobile/features/write/write_controller.dart';
import 'package:flutter_test/flutter_test.dart';

import 'fixtures.dart';

void main() {
  group('WriteController', () {
    test(
      'counts Unicode code points and validates exact normalized contract',
      () async {
        final harness = Harness();
        final controller = harness.controller;

        controller.draftChanged('😀' * 1900);
        expect(controller.codePointCount, 1900);
        expect(controller.showCounter, isFalse);
        controller.draftChanged('😀' * 1901);
        expect(controller.showCounter, isTrue);

        controller.draftChanged('');
        await controller.review();
        expect(controller.validationMessage, isNotNull);
        expect(harness.uuids.calls, 0);

        controller.draftChanged('a\u0000b');
        await controller.review();
        expect(controller.validationMessage, isNotNull);

        controller.draftChanged('  first\r\nsecond  ');
        await controller.review();
        expect(controller.phase, WritePhase.confirming);
        expect(controller.snapshot!.normalizedText, 'first\nsecond');
        expect(harness.uuids.calls, 1);
      },
    );

    test('UUID generator emits canonical random version 4 values', () {
      final generated = <String>{};
      final generator = RandomSubmissionUuidGenerator();
      for (var index = 0; index < 32; index++) {
        final value = generator.generate();
        expect(
          RegExp(
            r'^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$',
          ).hasMatch(value),
          isTrue,
        );
        generated.add(value);
      }
      expect(generated, hasLength(32));
    });

    test('UTC week boundary is Monday midnight', () {
      final harness = Harness(clock: () => DateTime.utc(2030, 1, 7));
      expect(harness.controller.weekStart, DateTime.utc(2030, 1, 7));
    });

    test(
      'confirmation freezes UUID, region, version, and normalized bytes',
      () async {
        final harness = Harness();
        final controller = harness.controller;
        controller.draftChanged(syntheticReflection());
        await controller.review();
        final before = controller.snapshot!;
        final requestBytes = List<int>.from(before.requestBytes);

        controller.draftChanged('mutated');
        expect(controller.snapshot!.submissionId, before.submissionId);
        expect(controller.snapshot!.requestBytes, requestBytes);

        await controller.confirm();
        expect(harness.storage.events, [
          'pending:${before.submissionId}',
          'clear',
        ]);
        expect(harness.api.createSessionCalls, 1);
        expect(harness.api.submissions, hasLength(1));
        expect(harness.api.submissions.single, requestBytes);
        expect(controller.phase, WritePhase.accepted);
        expect(controller.draft, isEmpty);
        expect(controller.snapshot, isNull);
      },
    );

    test(
      'duplicate confirmation cannot create another UUID or submission',
      () async {
        final harness = Harness()..api.submitGate = Completer<void>();
        harness.controller.draftChanged('One week, one reflection.');
        await harness.controller.review();
        final first = harness.controller.confirm();
        final second = harness.controller.confirm();
        await Future<void>.delayed(Duration.zero);
        expect(harness.uuids.calls, 1);
        expect(harness.api.submissions, hasLength(1));
        harness.api.submitGate!.complete();
        await Future.wait([first, second]);
        expect(harness.api.submissions, hasLength(1));
      },
    );

    test(
      'pending write failure never creates session or sends payload',
      () async {
        final harness = Harness()..storage.pendingError = StateError('closed');
        harness.controller.draftChanged('Synthetic reflection.');
        await harness.controller.review();
        await harness.controller.confirm();
        expect(harness.api.createSessionCalls, 0);
        expect(harness.api.submissions, isEmpty);
        expect(harness.controller.safeErrorCode, 'SECURE_STORAGE_UNAVAILABLE');
      },
    );

    test(
      'accepted receipt clears draft, snapshot, and pending marker',
      () async {
        final harness = Harness()..api.submitReceipt = syntheticReceipt();
        harness.controller.draftChanged('Synthetic reflection.');
        await harness.controller.review();
        await harness.controller.confirm();
        expect(harness.controller.phase, WritePhase.accepted);
        expect(harness.controller.draft, isEmpty);
        expect(harness.controller.snapshot, isNull);
        expect(harness.storage.pending, isNull);
      },
    );

    test(
      'Write another clears accepted attempt state and starts fresh',
      () async {
        final harness = Harness();
        final controller = harness.controller;
        controller.draftChanged('Accepted synthetic reflection.');
        await controller.review();
        final id = controller.snapshot!.submissionId;
        await controller.confirm();

        await controller.writeAnother();

        expect(controller.phase, WritePhase.editing);
        expect(controller.draft, isEmpty);
        expect(controller.snapshot, isNull);
        expect(controller.catalogRetrySnapshot, isNull);
        expect(controller.retrySnapshot, isNull);
        expect(controller.receipt, isNull);
        expect(harness.storage.pending, isNull);
        expect(harness.storage.events, ['pending:$id', 'clear', 'clear']);
      },
    );

    test(
      '400 and 413 are definitive and permit a corrected new attempt',
      () async {
        for (final status in [400, 413]) {
          final harness = Harness()
            ..api.submitError = AgoraApiException(statusCode: status);
          harness.controller.draftChanged('Synthetic validation case.');
          await harness.controller.review();
          await harness.controller.confirm();
          expect(harness.controller.phase, WritePhase.editing);
          expect(harness.controller.validationMessage, isNotNull);
          expect(harness.storage.pending, isNull);
          expect(harness.controller.draft, 'Synthetic validation case.');

          harness.api.submitError = null;
          harness.controller.draftChanged('Synthetic corrected case.');
          await harness.controller.review();
          await harness.controller.confirm();
          expect(harness.controller.phase, WritePhase.accepted);
          expect(harness.api.submissions, hasLength(2));
        }
      },
    );

    test(
      'exhausted 401 remains reconcilable with the same pending UUID',
      () async {
        for (final error in [
          const AgoraApiException(
            statusCode: 401,
            problem: ProblemDto(
              type: 'urn:test',
              title: 'Session invalid',
              status: 401,
              detail: 'Session invalid',
              code: 'SESSION_INVALID',
              instance: 'test',
            ),
          ),
          const AgoraApiException(statusCode: 401),
        ]) {
          final harness = Harness()..api.submitError = error;
          harness.controller.draftChanged('Synthetic reflection.');
          await harness.controller.review();
          final frozen = harness.controller.snapshot!;
          await harness.controller.confirm();
          expect(harness.controller.phase, WritePhase.statusUnknown);
          expect(harness.storage.pending, frozen.submissionId);
          expect(harness.controller.retrySnapshot, same(frozen));
          expect(harness.api.submissions, hasLength(1));
          expect(harness.api.createSessionCalls, 1);
        }
      },
    );

    test(
      'uncertain timeout and 5xx preserve snapshot and identical retry bytes',
      () async {
        for (final failure in [
          TimeoutException('synthetic submission timeout'),
          const AgoraApiException(statusCode: 503),
        ]) {
          final harness = Harness()..api.submitError = failure;
          harness.controller.draftChanged('Synthetic immutable reflection.');
          await harness.controller.review();
          final id = harness.controller.snapshot!.submissionId;
          final bytes = List<int>.from(
            harness.controller.snapshot!.requestBytes,
          );
          await harness.controller.confirm();
          expect(harness.controller.phase, WritePhase.statusUnknown);
          expect(harness.storage.pending, id);

          harness.api.submitError = null;
          await harness.controller.retry();
          expect(harness.api.submissions, [bytes, bytes]);
          expect(
            harness.storage.events.where((event) => event == 'pending:$id'),
            hasLength(1),
          );
          expect(harness.controller.phase, WritePhase.accepted);
        }
      },
    );

    test('check status accepts or clears pending on 404', () async {
      final accepted = Harness()
        ..api.submitError = TimeoutException('synthetic accepted timeout');
      accepted.controller.draftChanged('Synthetic accepted later.');
      await accepted.controller.review();
      await accepted.controller.confirm();
      await accepted.controller.checkStatus();
      expect(accepted.controller.phase, WritePhase.accepted);

      final absent = Harness()
        ..api.submitError = TimeoutException('synthetic not-found timeout')
        ..api.receiptError = const AgoraApiException(statusCode: 404);
      absent.controller.draftChanged('Synthetic not found.');
      await absent.controller.review();
      await absent.controller.confirm();
      await absent.controller.checkStatus();
      expect(absent.controller.phase, WritePhase.editing);
      expect(absent.storage.pending, isNull);
      expect(absent.controller.draft, 'Synthetic not found.');
      expect(absent.controller.snapshot, isNull);
    });

    test(
      'SUBMISSION_CONFLICT reconciles, with 404 preserving the draft',
      () async {
        final error = const AgoraApiException(
          statusCode: 409,
          problem: ProblemDto(
            type: 'urn:test',
            title: 'Conflict',
            status: 409,
            detail: 'Conflict',
            code: 'SUBMISSION_CONFLICT',
            instance: 'test',
          ),
        );
        final accepted = Harness()
          ..api.submitError = error
          ..api.receipt = syntheticReceipt();
        accepted.controller.draftChanged('Synthetic receipt.');
        await accepted.controller.review();
        await accepted.controller.confirm();
        expect(accepted.controller.phase, WritePhase.accepted);

        final absent = Harness()
          ..api.submitError = error
          ..api.receiptError = const AgoraApiException(statusCode: 404);
        absent.controller.draftChanged('Safe fresh attempt.');
        await absent.controller.review();
        await absent.controller.confirm();
        expect(absent.controller.phase, WritePhase.editing);
        expect(absent.controller.draft, 'Safe fresh attempt.');
        expect(absent.storage.pending, isNull);
      },
    );

    test(
      '409/429 code-less and NETWORK_LIMIT failures remain status unknown',
      () async {
        for (final error in [
          const AgoraApiException(statusCode: 409),
          const AgoraApiException(statusCode: 429),
          const AgoraApiException(
            statusCode: 429,
            problem: ProblemDto(
              type: 'urn:test',
              title: 'Network limit',
              status: 429,
              detail: 'Rate limited',
              code: 'NETWORK_LIMIT',
              instance: 'test',
            ),
          ),
        ]) {
          final harness = Harness()
            ..api.submitError = error
            ..api.receiptError = const AgoraApiException(statusCode: 404);
          harness.controller.draftChanged('Synthetic rate-limit case.');
          await harness.controller.review();
          final id = harness.controller.snapshot!.submissionId;
          await harness.controller.confirm();
          expect(harness.controller.phase, WritePhase.statusUnknown);
          expect(harness.storage.pending, id);
          expect(harness.controller.draft, 'Synthetic rate-limit case.');
          expect(harness.api.receiptIds, isEmpty);
        }
      },
    );

    test(
      'receipt mismatches preserve pending and draft as status unknown',
      () async {
        for (final source in ['submit', 'get']) {
          final harness = Harness();
          harness.controller.draftChanged('Synthetic mismatch.');
          await harness.controller.review();
          final id = harness.controller.snapshot!.submissionId;
          if (source == 'submit') {
            harness.api.submitReceipt = ReceiptDto(
              submissionId: '00000000-0000-4000-8000-000000000099',
              weekStart: DateTime.utc(2030, 1, 7),
              status: ReceiptStatus.accepted,
            );
          } else {
            harness.api.submitError = TimeoutException('lost');
          }
          await harness.controller.confirm();
          if (source == 'get') {
            harness.api.requestedReceipt = ReceiptDto(
              submissionId: '00000000-0000-4000-8000-000000000099',
              weekStart: DateTime.utc(2030, 1, 7),
              status: ReceiptStatus.accepted,
            );
            await harness.controller.checkStatus();
          }
          expect(harness.controller.phase, WritePhase.statusUnknown);
          expect(harness.storage.pending, id);
          expect(harness.controller.draft, 'Synthetic mismatch.');
        }
      },
    );

    test('WEEKLY_LIMIT is not a recognized recovery branch', () async {
      final harness = Harness()
        ..api.submitError = const AgoraApiException(
          statusCode: 429,
          problem: ProblemDto(
            type: 'urn:test',
            title: 'Unknown problem',
            status: 429,
            detail: 'Unknown problem',
            code: 'WEEKLY_LIMIT',
            instance: 'test',
          ),
        )
        ..api.receiptError = const AgoraApiException(statusCode: 404);
      harness.controller.draftChanged('Synthetic unknown 429.');
      await harness.controller.review();
      final id = harness.controller.snapshot!.submissionId;
      await harness.controller.confirm();
      expect(harness.controller.phase, WritePhase.statusUnknown);
      expect(harness.storage.pending, id);
      expect(harness.api.receiptIds, isEmpty);
    });

    test(
      'stale catalog confirmed 404 auto-sends with a fresh request UUID',
      () async {
        final harness = Harness()
          ..api.submitErrors = [
            const AgoraApiException(
              statusCode: 409,
              problem: ProblemDto(
                type: 'urn:test',
                title: 'stale',
                status: 409,
                detail: 'stale',
                code: 'REGION_CATALOG_STALE',
                instance: 'test',
              ),
            ),
            null,
          ]
          ..api.receiptError = const AgoraApiException(statusCode: 404)
          ..api.catalogVersion = 2;
        harness.controller.draftChanged('Synthetic stale catalog.');
        await harness.controller.review();
        final original = harness.controller.snapshot!;
        final originalBytes = List<int>.from(original.requestBytes);

        await harness.controller.confirm();

        expect(harness.controller.phase, WritePhase.accepted);
        expect(original.regionCatalogVersion, 1);
        expect(original.requestBytes, originalBytes);
        expect(harness.uuids.calls, 2);
        expect(harness.api.receiptIds, [original.submissionId]);
        expect(harness.api.catalogCalls, 1);
        expect(harness.api.submissions, hasLength(2));
        expect(harness.storage.pending, isNull);
        expect(harness.storage.events, [
          'pending:${original.submissionId}',
          'clear',
          'region:CA:2',
          'pending:${harness.uuids.last}',
          'clear',
        ]);

        final refreshed = harness.controller.receipt!;
        final refreshedRequest =
            jsonDecode(utf8.decode(harness.api.submissions.last))
                as Map<String, Object?>;
        expect(refreshedRequest['submission_id'], harness.uuids.last);
        expect(refreshedRequest['submission_id'], isNot(original.submissionId));
        expect(refreshedRequest['text'], original.normalizedText);
        expect(refreshedRequest['region_catalog_version'], 2);
        expect(refreshed.submissionId, harness.uuids.last);
        expect(harness.controller.phase, WritePhase.accepted);
      },
    );

    test('second stale catalog response stays reconcilable', () async {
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
      final harness = Harness()
        ..api.submitErrors = [stale, stale]
        ..api.receiptError = const AgoraApiException(statusCode: 404)
        ..api.catalogVersion = 2;
      harness.controller.draftChanged('Synthetic immutable catalog retry.');
      await harness.controller.review();
      final original = harness.controller.snapshot!;

      await harness.controller.confirm();

      expect(harness.controller.phase, WritePhase.statusUnknown);
      expect(harness.api.submissions, hasLength(2));
      expect(harness.api.receiptIds, [original.submissionId]);
      expect(harness.api.catalogCalls, 1);
      expect(harness.uuids.calls, 2);
      expect(
        harness.controller.retrySnapshot!.submissionId,
        isNot(original.submissionId),
      );
      expect(harness.storage.pending, harness.uuids.last);
    });

    test(
      'cancel and validation allow unlimited same-session new attempts',
      () async {
        final harness = Harness();
        final controller = harness.controller;
        controller.draftChanged('first');
        await controller.review();
        final first = controller.snapshot!.submissionId;
        controller.cancelConfirmation();
        controller.draftChanged('second');
        await controller.review();
        expect(controller.snapshot!.submissionId, isNot(first));
        expect(harness.uuids.calls, 2);
      },
    );
  });
}

final class Harness {
  Harness({this.clock})
    : storage = RecordingStorage(),
      api = RecordingApi(),
      uuids = CountingUuids();

  final RecordingStorage storage;
  final RecordingApi api;
  final CountingUuids uuids;
  final DateTime Function()? clock;
  late final WriteController controller = WriteController(
    storage: storage,
    api: api,
    region: const RegionDto(code: 'CA', name: 'Canada'),
    catalogVersion: 1,
    uuidGenerator: uuids,
    clock: clock,
  );
}

final class CountingUuids implements SubmissionUuidGenerator {
  int calls = 0;
  String get last =>
      '00000000-0000-4000-8000-${calls.toString().padLeft(12, '0')}';

  @override
  String generate() {
    calls++;
    return last;
  }
}

final class RecordingStorage implements SecureStoragePort {
  String? pending;
  Object? pendingError;
  Object? readError;
  Object? clearError;
  StoredRegionPreference? region;
  final events = <String>[];

  @override
  Future<StoredRegionPreference?> getRegionPreference() async => null;
  @override
  Future<void> setRegionPreference(StoredRegionPreference preference) async {
    region = preference;
    events.add('region:${preference.regionCode}:${preference.catalogVersion}');
  }

  @override
  Future<void> clearRegionPreference() async {}
  @override
  Future<String?> getPendingReceipt() async {
    if (readError != null) throw readError!;
    return pending;
  }

  @override
  Future<void> setPendingReceipt(String id) async {
    events.add('pending:$id');
    final error = pendingError;
    if (error != null) throw error;
    pending = id;
  }

  @override
  Future<void> clearPendingReceipt() async {
    events.add('clear');
    if (clearError != null) throw clearError!;
    pending = null;
  }
}

final class RecordingApi implements FrozenSubmissionApiPort {
  int createSessionCalls = 0;
  int catalogCalls = 0;
  int catalogVersion = 1;
  final receiptIds = <String>[];
  Object? submitError;
  Object? receiptError;
  List<Object?> submitErrors = <Object?>[];
  Completer<void>? submitGate;
  ReceiptDto receipt = syntheticReceipt();
  ReceiptDto? submitReceipt;
  ReceiptDto? requestedReceipt;
  final submissions = <List<int>>[];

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
    return submitReceipt ??
        ReceiptDto(
          submissionId: requestId,
          weekStart: DateTime.utc(2030, 1, 7),
          status: ReceiptStatus.accepted,
        );
  }

  @override
  Future<ReceiptDto> submit(
    SubmissionRequestDto request, {
    required String bearerToken,
  }) => throw UnimplementedError();
  @override
  Future<AnonymousSessionDto> createAnonymousSession() async {
    createSessionCalls++;
    return AnonymousSessionDto(
      token: 'memory-only-token',
      expiresAt: DateTime.utc(2035),
      weekStart: DateTime.utc(2030, 1, 7),
    );
  }

  @override
  Future<ReceiptDto> getReceipt(String submissionId) async {
    receiptIds.add(submissionId);
    if (receiptError != null) throw receiptError!;
    return requestedReceipt ??
        ReceiptDto(
          submissionId: submissionId,
          weekStart: receipt.weekStart,
          status: receipt.status,
        );
  }

  @override
  Future<RegionCatalogDto> getRegions() async {
    catalogCalls++;
    return RegionCatalogDto(
      catalogVersion: catalogVersion,
      regions: const [RegionDto(code: 'CA', name: 'Canada')],
    );
  }

  @override
  Future<ResolvedRegionDto> resolveRegion(double latitude, double longitude) =>
      throw UnimplementedError();
}

ReceiptDto syntheticReceipt() => ReceiptDto(
  submissionId: '00000000-0000-4000-8000-000000000001',
  weekStart: DateTime.utc(2030, 1, 7),
  status: ReceiptStatus.accepted,
);
