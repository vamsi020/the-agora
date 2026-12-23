import '../api/contracts.dart';

export 'secure_storage.dart';

abstract interface class LocationPort {
  Future<LocationFix> requestSingleCoarseFix();
}

final class LocationFix {
  const LocationFix({required this.latitude, required this.longitude});

  final double latitude;
  final double longitude;
}

abstract interface class ScreenProtectionPort {
  Future<void> protectSensitiveSurface();
  Future<void> clearProtection();
}

abstract interface class AgoraApiPort {
  Future<RegionCatalogDto> getRegions();
  Future<ResolvedRegionDto> resolveRegion(double latitude, double longitude);
  Future<AnonymousSessionDto> createAnonymousSession();
  Future<ReceiptDto> submit(
    SubmissionRequestDto request, {
    required String bearerToken,
  });
  Future<ReceiptDto> getReceipt(String submissionId);
}

/// Optional capability for sending the exact immutable bytes frozen at review.
///
/// Write controllers use this when available so retries cannot be affected by
/// editor or serialization changes. The legacy submit contract remains useful
/// for independently supplied API fakes and spec-004 compatibility tests.
abstract interface class FrozenSubmissionApiPort implements AgoraApiPort {
  Future<ReceiptDto> submitSnapshot({
    required List<int> requestBytes,
    required String bearerToken,
  });
}
