import 'dart:math';

import 'package:flutter/foundation.dart';

import '../../api/agora_api_client.dart';
import '../../api/contracts.dart';
import '../../core/ports.dart';
import '../../core/submission_snapshot.dart';
import '../../core/text_contract.dart';

/// Generates canonical random UUIDv4 values without persistent device identity.
abstract interface class SubmissionUuidGenerator {
  String generate();
}

/// Cryptographically random UUIDs are request identities, never install identity.
final class RandomSubmissionUuidGenerator implements SubmissionUuidGenerator {
  RandomSubmissionUuidGenerator([Random? random])
    : _random = random ?? Random.secure();

  final Random _random;

  @override
  String generate() {
    final bytes = List<int>.generate(16, (_) => _random.nextInt(256));
    bytes[6] = (bytes[6] & 0x0f) | 0x40;
    bytes[8] = (bytes[8] & 0x3f) | 0x80;
    String hex(int value) => value.toRadixString(16).padLeft(2, '0');
    final value = bytes.map(hex).join();
    return '${value.substring(0, 8)}-${value.substring(8, 12)}-'
        '${value.substring(12, 16)}-${value.substring(16, 20)}-'
        '${value.substring(20)}';
  }
}

/// Memory-only Write state machine for one immutable submission attempt.
///
/// The snapshot and bearer remain process memory only. Pending storage receives
/// the random UUID before any network send; raw text and payload bytes never
/// cross the secure-storage port.
final class WriteController extends ChangeNotifier {
  WriteController({
    required SecureStoragePort storage,
    required FrozenSubmissionApiPort api,
    required this.region,
    required this.catalogVersion,
    SubmissionUuidGenerator? uuidGenerator,
    DateTime Function()? clock,
  }) : _storage = storage,
       _api = api,
       _uuidGenerator = uuidGenerator ?? RandomSubmissionUuidGenerator(),
       _clock = clock ?? DateTime.now;

  final SecureStoragePort _storage;
  final FrozenSubmissionApiPort _api;
  final SubmissionUuidGenerator _uuidGenerator;
  final DateTime Function() _clock;

  RegionDto region;
  int catalogVersion;
  String draft = '';
  WritePhase phase = WritePhase.editing;
  String? validationMessage;
  NormalizedSubmissionSnapshot? _snapshot;
  NormalizedSubmissionSnapshot? _catalogRetrySnapshot;
  ReceiptDto? receipt;
  String? safeErrorCode;
  AnonymousSessionDto? _session;
  bool _busy = false;
  bool _disposed = false;
  bool _recoveryStarted = false;

  bool get isBusy => _busy;
  bool get isCheckingLaunchReceipt =>
      _recoveryStarted && phase == WritePhase.recovering;

  /// Reconciles a pending UUID left by process death without content recovery.
  Future<void> recoverPendingReceipt() async {
    if (_recoveryStarted || _busy) return;
    _recoveryStarted = true;
    _busy = true;
    phase = WritePhase.recovering;
    _notify();
    try {
      final pendingId = await _storage.getPendingReceipt();
      if (pendingId == null) {
        phase = WritePhase.editing;
        return;
      }
      try {
        final found = await _api.getReceipt(pendingId);
        if (!_matchesPendingReceipt(found, pendingId)) {
          _statusUnknown();
          safeErrorCode = 'PENDING_RECEIPT_INCONCLUSIVE';
          return;
        }
        await _accept(found);
      } on AgoraApiException catch (error) {
        if (error.statusCode == 404) {
          await launchFreshAfterRecovery();
        } else {
          _statusUnknown();
          safeErrorCode = 'PENDING_RECEIPT_INCONCLUSIVE';
        }
      } on Object {
        _statusUnknown();
        safeErrorCode = 'PENDING_RECEIPT_INCONCLUSIVE';
      }
    } on Object {
      _setSafeError('SECURE_STORAGE_UNAVAILABLE');
    } finally {
      _busy = false;
      _notify();
    }
  }

  /// Definitive launch 404: no process-memory recovery is allowed.
  ///
  /// Live receipt 404 handling deliberately uses [_startFreshAttempt] instead,
  /// which preserves the current draft for an explicit new attempt.
  Future<void> launchFreshAfterRecovery() async {
    try {
      await _storage.clearPendingReceipt();
      draft = '';
      _snapshot = null;
      _catalogRetrySnapshot = null;
      receipt = null;
      _session = null;
      validationMessage = null;
      safeErrorCode = null;
      phase = WritePhase.editing;
    } on Object {
      _setSafeError('SECURE_STORAGE_UNAVAILABLE');
    }
  }

  /// Original immutable request frozen by user confirmation.
  NormalizedSubmissionSnapshot? get snapshot => _snapshot;

  /// Distinct immutable request for the one allowed stale-catalog retry.
  NormalizedSubmissionSnapshot? get catalogRetrySnapshot =>
      _catalogRetrySnapshot;

  /// Active request bytes for Retry after an ambiguous response.
  NormalizedSubmissionSnapshot? get retrySnapshot =>
      _catalogRetrySnapshot ?? _snapshot;

  /// Public recovery boundary for a later process-recovery surface.
  WriteRecoveryState get recoveryState => WriteRecoveryState(
    phase: phase,
    submissionId: retrySnapshot?.submissionId,
    catalogVersion: retrySnapshot?.regionCatalogVersion,
    catalogRetryAvailable: _catalogRetrySnapshot != null,
  );

  int get codePointCount => draft.runes.length;
  bool get showCounter => codePointCount >= 1901;
  DateTime get weekStart => _utcWeekStart(_clock().toUtc());

  void draftChanged(String value) {
    if (_busy ||
        phase == WritePhase.accepted ||
        phase == WritePhase.confirming) {
      return;
    }
    draft = value;
    validationMessage = null;
    phase = WritePhase.editing;
    safeErrorCode = null;
    _notify();
  }

  Future<void> review() async {
    if (_busy || phase != WritePhase.editing) return;
    try {
      final normalized = NormalizedSubmissionSnapshot.normalize(draft);
      final id = canonicalUuidV4(_uuidGenerator.generate(), 'submission_id');
      _snapshot = NormalizedSubmissionSnapshot(
        submissionId: id,
        normalizedText: normalized,
        regionCode: region.code,
        regionCatalogVersion: catalogVersion,
      );
      validationMessage = null;
      phase = WritePhase.confirming;
      _notify();
    } on FormatException {
      validationMessage =
          'Use 1–2,000 characters after whitespace is normalized, with no control characters.';
      _notify();
    } on Object {
      _setSafeError('SUBMISSION_ID_UNAVAILABLE');
    }
  }

  void cancelConfirmation() {
    if (_busy || phase != WritePhase.confirming) return;
    phase = WritePhase.editing;
    _snapshot = null;
    _catalogRetrySnapshot = null;
    _notify();
  }

  /// Leaves the accepted acknowledgement and starts a fresh in-memory Write.
  Future<void> writeAnother() async {
    if (_busy || phase != WritePhase.accepted) return;
    _busy = true;
    _notify();
    try {
      await _storage.clearPendingReceipt();
      draft = '';
      _snapshot = null;
      _catalogRetrySnapshot = null;
      receipt = null;
      _session = null;
      validationMessage = null;
      safeErrorCode = null;
      phase = WritePhase.editing;
    } on Object {
      _setSafeError('SECURE_STORAGE_UNAVAILABLE');
    } finally {
      _busy = false;
      _notify();
    }
  }

  Future<void> confirm() async {
    if (phase != WritePhase.confirming || _busy || _snapshot == null) return;
    await _persistThenSend();
  }

  Future<void> retry() async {
    if (phase != WritePhase.statusUnknown || _busy || retrySnapshot == null) {
      return;
    }
    await _sendFrozen();
  }

  Future<void> checkStatus() async {
    if (phase != WritePhase.statusUnknown || _busy) return;
    final snapshotId = retrySnapshot?.submissionId;
    _busy = true;
    _notify();
    try {
      final id = snapshotId ?? await _storage.getPendingReceipt();
      if (id == null) {
        await _startFreshAttempt();
        return;
      }
      final found = await _api.getReceipt(id);
      if (!_matchesPendingReceipt(found, id)) {
        _statusUnknown();
        return;
      }
      await _accept(found);
    } on AgoraApiException catch (error) {
      if (error.statusCode == 404) {
        await _startFreshAttempt();
      } else if (error.statusCode == 409 || error.statusCode == 429) {
        _statusUnknown();
      } else {
        _statusUnknown();
      }
    } on Object {
      _statusUnknown();
    } finally {
      _busy = false;
      _notify();
    }
  }

  Future<void> _persistThenSend() async {
    final current = _snapshot;
    if (current == null) return;
    _busy = true;
    phase = WritePhase.submitting;
    _notify();
    try {
      // This write is deliberately ordered before session creation or submit.
      await _storage.setPendingReceipt(current.submissionId);
    } on Object {
      _busy = false;
      _setSafeError('SECURE_STORAGE_UNAVAILABLE');
      return;
    }
    _busy = false;
    await _sendFrozen();
  }

  Future<void> _sendFrozen() async {
    final current = retrySnapshot;
    if (current == null || _busy) return;
    _busy = true;
    phase = WritePhase.submitting;
    _notify();
    try {
      final result = await _submitFrozen(current);
      if (!_matchesPendingReceipt(result, current.submissionId)) {
        _statusUnknown();
        return;
      }
      await _accept(result);
    } on AgoraApiException catch (error) {
      await _handleApiFailure(error);
    } on Object {
      _statusUnknown();
    } finally {
      _busy = false;
      _notify();
    }
  }

  Future<ReceiptDto> _submitFrozen(NormalizedSubmissionSnapshot current) async {
    final session = await _activeSession();
    return _api.submitSnapshot(
      requestBytes: current.requestBytes,
      bearerToken: session.token,
    );
  }

  Future<void> _handleApiFailure(AgoraApiException error) async {
    if (error.statusCode == 401) {
      // The client already performs its single in-place session refresh. Any
      // remaining 401 is still non-definitive for submission outcome and must
      // remain reconcilable through Retry/Check status.
      _session = null;
      _statusUnknown();
      return;
    }
    if (error.statusCode == 400 || error.statusCode == 413) {
      try {
        await _storage.clearPendingReceipt();
        _snapshot = null;
        _catalogRetrySnapshot = null;
        phase = WritePhase.editing;
        validationMessage = 'Please review the reflection and try again.';
        safeErrorCode = null;
      } on Object {
        _setSafeError('SECURE_STORAGE_UNAVAILABLE');
      }
      return;
    }
    if (error.code == 'REGION_CATALOG_STALE') {
      await _recoverStaleCatalog();
      return;
    }
    if (error.code == 'NETWORK_LIMIT') {
      _statusUnknown();
      return;
    }
    if (error.code == 'SUBMISSION_CONFLICT') {
      await _reconcileConflict();
      return;
    }
    if (error.statusCode == 409 || error.statusCode == 429) {
      _statusUnknown();
      return;
    }
    if (error.statusCode >= 500 || error.statusCode == 408) {
      _statusUnknown();
      return;
    }
    _statusUnknown();
  }

  Future<void> _recoverStaleCatalog() async {
    final current = _snapshot;
    if (current == null) return;
    if (_catalogRetrySnapshot != null) {
      _statusUnknown();
      return;
    }
    try {
      final found = await _api.getReceipt(current.submissionId);
      if (!_matchesPendingReceipt(found, current.submissionId)) {
        _statusUnknown();
        return;
      }
      await _accept(found);
    } on AgoraApiException catch (error) {
      if (error.statusCode != 404) {
        _statusUnknown();
        return;
      }
      try {
        final fresh = await _api.getRegions();
        final selected = fresh.regions.where(
          (item) => item.code == region.code,
        );
        if (selected.isEmpty) {
          _setSafeError('REGION_UNAVAILABLE');
          return;
        }
        final retry = NormalizedSubmissionSnapshot(
          submissionId: canonicalUuidV4(
            _uuidGenerator.generate(),
            'submission_id',
          ),
          normalizedText: current.normalizedText,
          regionCode: selected.single.code,
          regionCatalogVersion: fresh.catalogVersion,
        );
        await _storage.clearPendingReceipt();
        await _storage.setRegionPreference(
          StoredRegionPreference(
            regionCode: selected.single.code,
            catalogVersion: fresh.catalogVersion,
          ),
        );
        region = selected.single;
        catalogVersion = fresh.catalogVersion;
        // Receipt 404 proves the old ID was never accepted. The refreshed
        // catalog therefore starts a distinct immutable request identity.
        _snapshot = retry;
        _catalogRetrySnapshot = retry;
        await _persistThenSend();
      } on Object {
        _setSafeError('REGION_CATALOG_RECOVERY_FAILED');
      }
    } on Object {
      _statusUnknown();
    }
  }

  Future<void> _reconcileConflict() async {
    final current = retrySnapshot;
    if (current == null) return;
    try {
      final found = await _api.getReceipt(current.submissionId);
      if (!_matchesPendingReceipt(found, current.submissionId)) {
        _statusUnknown();
        return;
      }
      await _accept(found);
    } on AgoraApiException catch (error) {
      if (error.statusCode == 404) {
        await _startFreshAttempt();
      } else {
        _statusUnknown();
      }
    } on Object {
      _statusUnknown();
    }
  }

  Future<void> _startFreshAttempt() async {
    try {
      await _storage.clearPendingReceipt();
      _snapshot = null;
      _catalogRetrySnapshot = null;
      phase = WritePhase.editing;
      validationMessage = null;
      safeErrorCode = null;
    } on Object {
      _setSafeError('SECURE_STORAGE_UNAVAILABLE');
    }
  }

  bool _matchesPendingReceipt(ReceiptDto found, String expectedId) {
    return found.submissionId == expectedId;
  }

  Future<void> _accept(ReceiptDto found) async {
    try {
      await _storage.clearPendingReceipt();
      receipt = found;
      draft = '';
      _snapshot = null;
      _catalogRetrySnapshot = null;
      _session = null;
      phase = WritePhase.accepted;
      safeErrorCode = null;
    } on Object {
      // Acceptance is known, but the local pending marker could not be cleared.
      // Keep the attempt and receipt available without exposing raw content.
      receipt = found;
      _statusUnknown();
    }
  }

  Future<AnonymousSessionDto> _activeSession() async {
    final now = _clock().toUtc();
    final active = _session;
    if (active != null && active.expiresAt.isAfter(now)) return active;
    final created = await _api.createAnonymousSession();
    _session = created;
    return created;
  }

  void _setSafeError(String code) {
    phase = WritePhase.safeError;
    safeErrorCode = code;
    _notify();
  }

  void _statusUnknown() {
    phase = WritePhase.statusUnknown;
    safeErrorCode = null;
  }

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    draft = '';
    _snapshot = null;
    _catalogRetrySnapshot = null;
    _session = null;
    super.dispose();
  }
}

enum WritePhase {
  recovering,
  editing,
  confirming,
  submitting,
  statusUnknown,
  accepted,
  safeError,
}

/// Deliberately content-free state for future receipt-recovery integration.
final class WriteRecoveryState {
  const WriteRecoveryState({
    required this.phase,
    required this.submissionId,
    required this.catalogVersion,
    required this.catalogRetryAvailable,
  });

  final WritePhase phase;
  final String? submissionId;
  final int? catalogVersion;
  final bool catalogRetryAvailable;

  bool get canRetry =>
      phase == WritePhase.statusUnknown && submissionId != null;
  bool get canCheckStatus => phase == WritePhase.statusUnknown;
}

DateTime _utcWeekStart(DateTime instant) {
  final date = DateTime.utc(instant.year, instant.month, instant.day);
  return date.subtract(Duration(days: date.weekday - DateTime.monday));
}
