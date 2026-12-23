import 'package:flutter/foundation.dart';

/// Exact persistent-key allowlist for the mobile client.
///
/// The values behind these keys are non-content recovery metadata. No generic
/// arbitrary-key storage API is exposed to feature code.
abstract final class SecureStorageKeys {
  static const String regionPreference = 'region_preference';
  static const String pendingReceipt = 'pending_receipt';
}

abstract interface class SecureStoragePort {
  Future<StoredRegionPreference?> getRegionPreference();
  Future<void> setRegionPreference(StoredRegionPreference preference);
  Future<void> clearRegionPreference();

  Future<String?> getPendingReceipt();
  Future<void> setPendingReceipt(String submissionId);
  Future<void> clearPendingReceipt();
}

@immutable
final class StoredRegionPreference {
  const StoredRegionPreference({
    required this.regionCode,
    required this.catalogVersion,
  });

  final String regionCode;
  final int catalogVersion;
}

/// Platform-neutral security metadata; platform adapters must honor it.
abstract final class SecureStorageContract {
  static const String androidFileName = 'agora_secure';
  static const String iosKeychainService = 'com.vamsi020.agora.secureStorage';
  static const String iosAccessibility = 'afterFirstUnlockThisDeviceOnly';
  static const bool iosSynchronizable = false;
  static const bool iosBackupIncluded = false;
}
