import 'ports.dart';

/// In-memory secure-storage fake for unit/state-machine tests.
///
/// The fake intentionally allows only the same two typed operations as the
/// production port. It does not model platform persistence guarantees.
final class FakeSecureStorage implements SecureStoragePort {
  FakeSecureStorage({
    StoredRegionPreference? regionPreference,
    String? pendingReceipt,
  }) {
    _regionPreference = regionPreference;
    _pendingReceipt = pendingReceipt;
  }

  StoredRegionPreference? _regionPreference;
  String? _pendingReceipt;

  @override
  Future<StoredRegionPreference?> getRegionPreference() async =>
      _regionPreference;

  @override
  Future<void> setRegionPreference(StoredRegionPreference preference) async {
    _regionPreference = preference;
  }

  @override
  Future<void> clearRegionPreference() async {
    _regionPreference = null;
  }

  @override
  Future<String?> getPendingReceipt() async => _pendingReceipt;

  @override
  Future<void> setPendingReceipt(String submissionId) async {
    _pendingReceipt = submissionId;
  }

  @override
  Future<void> clearPendingReceipt() async {
    _pendingReceipt = null;
  }
}

/// Deterministic coarse-location fake. It may return a fix or throw once to test
/// manual fallback behavior without simulating OS permission APIs.
final class FakeLocation implements LocationPort {
  FakeLocation({LocationFix? fix, Object? error}) {
    _fix = fix;
    _error = error;
  }

  LocationFix? _fix;
  Object? _error;
  int requestCount = 0;

  @override
  Future<LocationFix> requestSingleCoarseFix() async {
    requestCount++;
    final error = _error;
    if (error != null) {
      _error = null;
      throw error;
    }
    final fix = _fix;
    if (fix == null) throw StateError('No fake location result configured.');
    return fix;
  }

  void setResult({LocationFix? fix, Object? error}) {
    _fix = fix;
    _error = error;
  }
}

/// In-memory screen-protection fake with observable nesting-safe state for UI
/// lifecycle tests.
final class FakeScreenProtection implements ScreenProtectionPort {
  bool isProtected = false;

  @override
  Future<void> protectSensitiveSurface() async {
    isProtected = true;
  }

  @override
  Future<void> clearProtection() async {
    isProtected = false;
  }
}
