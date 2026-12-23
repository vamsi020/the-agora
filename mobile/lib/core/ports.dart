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
