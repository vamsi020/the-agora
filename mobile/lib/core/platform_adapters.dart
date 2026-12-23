import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

import 'ports.dart';

/// Method-channel implementation of Agora's non-content platform ports.
///
/// Native handlers must reject unknown keys and operations. Platform failures are
/// surfaced as [PlatformAdapterException]; callers must fail closed rather than
/// falling back to unencrypted storage.
final class AgoraMethodChannelSecureStorage implements SecureStoragePort {
  const AgoraMethodChannelSecureStorage({
    this.channel = const MethodChannel(SecureStorageChannel.name),
  });

  final MethodChannel channel;

  @override
  Future<StoredRegionPreference?> getRegionPreference() async {
    final value = await _invoke<String?>(SecureStorageChannel.read, {
      'key': SecureStorageKeys.regionPreference,
    });
    if (value == null) return null;
    try {
      final decoded = jsonDecode(value);
      if (decoded is! Map<String, Object?> ||
          decoded.length != 2 ||
          decoded['region_code'] is! String ||
          decoded['catalog_version'] is! int) {
        throw const FormatException('Invalid region preference payload.');
      }
      return StoredRegionPreference(
        regionCode: decoded['region_code']! as String,
        catalogVersion: decoded['catalog_version']! as int,
      );
    } on FormatException {
      throw const PlatformAdapterException(
        'secure_storage_corrupt',
        'Securely stored region preference could not be read.',
      );
    }
  }

  @override
  Future<void> setRegionPreference(StoredRegionPreference preference) => _write(
    SecureStorageKeys.regionPreference,
    jsonEncode({
      'region_code': preference.regionCode,
      'catalog_version': preference.catalogVersion,
    }),
  );

  @override
  Future<void> clearRegionPreference() =>
      _delete(SecureStorageKeys.regionPreference);

  @override
  Future<String?> getPendingReceipt() => _invoke<String?>(
    SecureStorageChannel.read,
    {'key': SecureStorageKeys.pendingReceipt},
  );

  @override
  Future<void> setPendingReceipt(String submissionId) =>
      _write(SecureStorageKeys.pendingReceipt, submissionId);

  @override
  Future<void> clearPendingReceipt() =>
      _delete(SecureStorageKeys.pendingReceipt);

  Future<void> _write(String key, String value) =>
      _invoke<void>(SecureStorageChannel.write, {'key': key, 'value': value});

  Future<void> _delete(String key) =>
      _invoke<void>(SecureStorageChannel.delete, {'key': key});

  Future<T> _invoke<T>(String method, Map<String, Object?> arguments) async {
    try {
      final result = await channel.invokeMethod<T>(method, arguments);
      if (result is T) return result;
      throw StateError('Native secure storage returned an unexpected value.');
    } on PlatformException catch (error) {
      throw PlatformAdapterException(
        error.code,
        error.message ?? 'Native secure storage operation failed.',
      );
    }
  }
}

/// One-shot location adapter. Coordinates exist only in the returned value and
/// must not be copied to persistent state or logs.
final class AgoraMethodChannelLocation implements LocationPort {
  const AgoraMethodChannelLocation({
    this.channel = const MethodChannel(LocationChannel.name),
  });

  final MethodChannel channel;

  @override
  Future<LocationFix> requestSingleCoarseFix() async {
    try {
      final result = await channel.invokeMapMethod<String, Object?>(
        LocationChannel.requestSingleCoarseFix,
      );
      if (result == null ||
          result['latitude'] is! num ||
          result['longitude'] is! num) {
        throw const PlatformAdapterException(
          'location_invalid',
          'Native location did not return a valid coordinate pair.',
        );
      }
      final latitude = (result['latitude']! as num).toDouble();
      final longitude = (result['longitude']! as num).toDouble();
      if (latitude < -90 ||
          latitude > 90 ||
          longitude < -180 ||
          longitude > 180) {
        throw const PlatformAdapterException(
          'location_invalid',
          'Native location returned coordinates outside valid bounds.',
        );
      }
      return LocationFix(latitude: latitude, longitude: longitude);
    } on PlatformException catch (error) {
      throw PlatformAdapterException(
        error.code,
        error.message ?? 'Approximate location could not be resolved.',
      );
    }
  }
}

/// Native screenshot/app-switcher protection control for sensitive surfaces.
final class AgoraMethodChannelScreenProtection implements ScreenProtectionPort {
  const AgoraMethodChannelScreenProtection({
    this.channel = const MethodChannel(ScreenProtectionChannel.name),
  });

  final MethodChannel channel;

  @override
  Future<void> protectSensitiveSurface() =>
      _invoke(ScreenProtectionChannel.protect);

  @override
  Future<void> clearProtection() => _invoke(ScreenProtectionChannel.clear);

  Future<void> _invoke(String method) async {
    try {
      await channel.invokeMethod<void>(method);
    } on PlatformException catch (error) {
      throw PlatformAdapterException(
        error.code,
        error.message ?? 'Native screen protection operation failed.',
      );
    }
  }
}

/// Safe native failure with a stable code and no sensitive payload data.
@immutable
final class PlatformAdapterException implements Exception {
  const PlatformAdapterException(this.code, this.message);

  final String code;
  final String message;

  @override
  String toString() => 'PlatformAdapterException($code)';
}

abstract final class SecureStorageChannel {
  static const String name = 'com.vamsi020.agora/secure_storage';
  static const String read = 'read';
  static const String write = 'write';
  static const String delete = 'delete';
}

abstract final class LocationChannel {
  static const String name = 'com.vamsi020.agora/location';
  static const String requestSingleCoarseFix = 'requestSingleCoarseFix';
}

abstract final class ScreenProtectionChannel {
  static const String name = 'com.vamsi020.agora/screen_protection';
  static const String protect = 'protect';
  static const String clear = 'clear';
}
