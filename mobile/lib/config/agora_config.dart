import 'package:flutter/foundation.dart';

enum AgoraPlatform { android, ios }

/// Runtime configuration assembled from compile-time values.
///
/// Composition must explicitly select the platform before an emulator default is
/// used. Absolute HTTPS overrides are accepted for physical devices and other
/// trusted development hosts.
@immutable
final class AgoraConfig {
  factory AgoraConfig.fromEnvironment({
    required AgoraPlatform platform,
    String baseUrl = const String.fromEnvironment('AGORA_API_BASE_URL'),
  }) {
    final effective = baseUrl.isEmpty
        ? switch (platform) {
            AgoraPlatform.android => androidEmulatorBaseUrl,
            AgoraPlatform.ios => iosSimulatorBaseUrl,
          }
        : baseUrl;
    return AgoraConfig._(baseUrl: _validateOrigin(effective));
  }

  factory AgoraConfig.explicit(String baseUrl) =>
      AgoraConfig._(baseUrl: _validateOrigin(baseUrl));

  const AgoraConfig._({required this.baseUrl});

  final Uri baseUrl;

  static const String androidEmulatorBaseUrl = 'https://10.0.2.2:8443';
  static const String iosSimulatorBaseUrl = 'https://127.0.0.1:8443';

  static const Duration connectTimeout = Duration(seconds: 5);
  static const Duration regionTimeout = Duration(seconds: 10);
  static const Duration submissionTimeout = Duration(seconds: 15);

  static Uri _validateOrigin(String value) {
    final parsed = Uri.tryParse(value);
    if (parsed == null ||
        parsed.scheme != 'https' ||
        parsed.host.isEmpty ||
        parsed.userInfo.isNotEmpty ||
        parsed.query.isNotEmpty ||
        parsed.fragment.isNotEmpty) {
      throw const FormatException(
        'AGORA_API_BASE_URL must be an absolute HTTPS URL without credentials, query, or fragment.',
      );
    }
    if (parsed.path != '' && parsed.path != '/') {
      throw const FormatException(
        'AGORA_API_BASE_URL must not contain a path.',
      );
    }
    return parsed.replace(path: '/');
  }
}
