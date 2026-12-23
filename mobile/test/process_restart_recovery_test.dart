import 'dart:async';

import 'package:agora_mobile/api/agora_api_client.dart';
import 'package:agora_mobile/api/contracts.dart';
import 'package:agora_mobile/core/ports.dart';
import 'package:agora_mobile/features/write/write_controller.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  group('process restart recovery', () {
    test('accepted receipt is transient and uses server week', () async {
      final storage = RestartStorage()
        ..pending = '00000000-0000-4000-8000-000000000010';
      final api = RestartApi(
        receipt: serverReceipt('00000000-0000-4000-8000-000000000010'),
      );
      final controller = restartController(storage, api);

      await controller.recoverPendingReceipt();

      expect(controller.phase, WritePhase.accepted);
      expect(
        controller.receipt!.weekStart,
        serverReceipt('00000000-0000-4000-8000-000000000010').weekStart,
      );
      expect(controller.draft, isEmpty);
      expect(controller.snapshot, isNull);
      expect(api.sessionCalls, 0);
      expect(storage.pending, isNull);
      controller.dispose();

      final secondProcess = restartController(storage, api);
      await secondProcess.recoverPendingReceipt();
      expect(secondProcess.phase, WritePhase.editing);
      expect(secondProcess.receipt, isNull);
    });

    test('404 explicitly clears all launch memory and pending state', () async {
      final storage = RestartStorage()
        ..pending = '00000000-0000-4000-8000-000000000011';
      final controller = restartController(
        storage,
        RestartApi(receiptError: const AgoraApiException(statusCode: 404)),
      );
      controller
        ..draft = 'forced stale process draft'
        ..receipt = serverReceipt('00000000-0000-4000-8000-000000000011');
      await controller.review();
      expect(controller.snapshot, isNotNull);

      await controller.recoverPendingReceipt();

      expect(controller.phase, WritePhase.editing);
      expect(controller.draft, isEmpty);
      expect(controller.snapshot, isNull);
      expect(controller.receipt, isNull);
      expect(controller.retrySnapshot, isNull);
      expect(storage.pending, isNull);
    });

    test(
      'accepted recovery can Write another without an accepted lock',
      () async {
        final storage = RestartStorage()
          ..pending = '00000000-0000-4000-8000-000000000014';
        final controller = restartController(
          storage,
          RestartApi(
            receipt: serverReceipt('00000000-0000-4000-8000-000000000014'),
          ),
        );
        await controller.recoverPendingReceipt();
        expect(controller.phase, WritePhase.accepted);

        await controller.writeAnother();

        expect(controller.phase, WritePhase.editing);
        expect(controller.draft, isEmpty);
        expect(controller.receipt, isNull);
        expect(storage.pending, isNull);
      },
    );

    test(
      'inconclusive lookup preserves pending and cannot retry payload',
      () async {
        final storage = RestartStorage()
          ..pending = '00000000-0000-4000-8000-000000000012';
        final api = RestartApi(receiptError: TimeoutException('offline'));
        final controller = restartController(storage, api);
        await controller.recoverPendingReceipt();
        expect(controller.phase, WritePhase.statusUnknown);
        expect(controller.retrySnapshot, isNull);
        expect(controller.recoveryState.canRetry, isFalse);
        expect(controller.recoveryState.canCheckStatus, isTrue);
        expect(storage.pending, isNotNull);
        expect(api.sessionCalls, 0);
      },
    );

    test('secure storage read and accepted-clear failures are safe', () async {
      final readStorage = RestartStorage()..readError = StateError('locked');
      final readApi = RestartApi(
        receipt: serverReceipt('00000000-0000-4000-8000-000000000013'),
      );
      final readController = restartController(readStorage, readApi);
      await readController.recoverPendingReceipt();
      expect(readController.phase, WritePhase.safeError);
      expect(readController.safeErrorCode, 'SECURE_STORAGE_UNAVAILABLE');
      expect(readApi.receiptIds, isEmpty);

      final clearStorage = RestartStorage()
        ..pending = '00000000-0000-4000-8000-000000000013'
        ..clearError = StateError('locked');
      final clearController = restartController(clearStorage, readApi);
      await clearController.recoverPendingReceipt();
      expect(clearController.phase, WritePhase.statusUnknown);
      expect(
        clearController.receipt?.submissionId,
        serverReceipt('00000000-0000-4000-8000-000000000013').submissionId,
      );
      expect(
        clearController.receipt?.weekStart,
        serverReceipt('00000000-0000-4000-8000-000000000013').weekStart,
      );
      expect(clearStorage.pending, isNotNull);
    });
  });
}

WriteController restartController(RestartStorage storage, RestartApi api) =>
    WriteController(
      storage: storage,
      api: api,
      region: const RegionDto(code: 'CA', name: 'Canada'),
      catalogVersion: 1,
    );

ReceiptDto serverReceipt(String submissionId) => ReceiptDto(
  submissionId: submissionId,
  weekStart: DateTime.utc(2031, 2, 3),
  status: ReceiptStatus.accepted,
);

class RestartStorage implements SecureStoragePort {
  String? pending;
  Object? readError;
  Object? clearError;
  StoredRegionPreference region = const StoredRegionPreference(
    regionCode: 'CA',
    catalogVersion: 1,
  );

  @override
  Future<StoredRegionPreference?> getRegionPreference() async => region;
  @override
  Future<void> setRegionPreference(StoredRegionPreference preference) async =>
      region = preference;
  @override
  Future<void> clearRegionPreference() async {}
  @override
  Future<String?> getPendingReceipt() async {
    if (readError != null) throw readError!;
    return pending;
  }

  @override
  Future<void> setPendingReceipt(String id) async => pending = id;
  @override
  Future<void> clearPendingReceipt() async {
    if (clearError != null) throw clearError!;
    pending = null;
  }
}

class RestartApi implements FrozenSubmissionApiPort {
  RestartApi({this.receipt, this.receiptError});
  final ReceiptDto? receipt;
  final Object? receiptError;
  final List<String> receiptIds = [];
  int sessionCalls = 0;

  @override
  Future<ReceiptDto> getReceipt(String id) async {
    receiptIds.add(id);
    if (receiptError != null) throw receiptError!;
    return receipt!;
  }

  @override
  Future<AnonymousSessionDto> createAnonymousSession() async {
    sessionCalls++;
    throw StateError('bootstrap must not create a session');
  }

  @override
  Future<ReceiptDto> submitSnapshot({
    required List<int> requestBytes,
    required String bearerToken,
  }) => throw UnimplementedError();
  @override
  Future<ReceiptDto> submit(
    SubmissionRequestDto request, {
    required String bearerToken,
  }) => throw UnimplementedError();
  @override
  Future<RegionCatalogDto> getRegions() => throw UnimplementedError();
  @override
  Future<ResolvedRegionDto> resolveRegion(double latitude, double longitude) =>
      throw UnimplementedError();
}
