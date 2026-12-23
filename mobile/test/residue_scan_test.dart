import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  test(
    'mobile package has no legacy identity, quota, or HMAC compatibility residue',
    () {
      final fragments = <String>[
        ['install', 'uuid'].join('_'),
        ['install', 'UUID'].join(' '),
        ['X-Agora-', 'Install-ID'].join(),
        ['accepted', 'receipt'].join('_'),
        ['weekly_', 'pseudonym'].join(),
        ['weekly ', 'limit'].join(),
        ['AGORA_', 'HMAC'].join(),
        ['badCertificate', 'Callback'].join(),
        ['ACCESS_', 'FINE_LOCATION'].join(),
        ['NSLocationAlways', 'AndWhenInUseUsageDescription'].join(),
      ];
      final root = Directory.current;
      final violations = <String>[];
      for (final entity in root.listSync(recursive: true, followLinks: false)) {
        if (entity is! File) {
          continue;
        }
        const textExtensions = <String>{
          '.dart',
          '.gradle',
          '.kts',
          '.md',
          '.plist',
          '.properties',
          '.swift',
          '.xml',
          '.yaml',
          '.yml',
        };
        if (entity.path.contains('/build/') ||
            entity.path.contains('/.dart_tool/') ||
            !textExtensions.any(entity.path.endsWith)) {
          continue;
        }
        final content = entity.readAsStringSync();
        for (final fragment in fragments) {
          if (content.contains(fragment)) {
            violations.add('${entity.path}: $fragment');
          }
        }
      }
      expect(violations, isEmpty, reason: violations.join('\n'));
    },
  );

  test('platform files preserve HTTPS and coarse-location baselines', () {
    final androidManifest = File(
      'android/app/src/main/AndroidManifest.xml',
    ).readAsStringSync();
    final backupRules = File(
      'android/app/src/main/res/xml/backup_rules.xml',
    ).readAsStringSync();
    final extractionRules = File(
      'android/app/src/main/res/xml/data_extraction_rules.xml',
    ).readAsStringSync();
    final androidBuild = File(
      'android/app/build.gradle.kts',
    ).readAsStringSync();
    final iosProject = File(
      'ios/Runner.xcodeproj/project.pbxproj',
    ).readAsStringSync();
    final iosPlist = File('ios/Runner/Info.plist').readAsStringSync();

    expect(androidManifest, isNot(contains('usesCleartextTraffic="true"')));
    expect(androidManifest, isNot(contains('networkSecurityConfig')));
    expect(
      androidManifest,
      contains('android.permission.ACCESS_COARSE_LOCATION'),
    );
    expect(androidManifest, contains('fullBackupContent'));
    expect(androidManifest, contains('dataExtractionRules'));
    expect(backupRules, contains('path="agora_secure.xml"'));
    expect(backupRules, contains('<exclude domain="sharedpref"'));
    expect(extractionRules, contains('path="agora_secure.xml"'));
    expect(extractionRules, contains('cloud-backup'));
    expect(extractionRules, contains('device-transfer'));
    expect(androidBuild, contains('minSdk = 23'));
    expect(iosProject, contains('IPHONEOS_DEPLOYMENT_TARGET = 13.0;'));
    expect(iosPlist, contains('NSLocationWhenInUseUsageDescription'));
    expect(
      iosPlist,
      contains('kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly'),
    );
    expect(iosPlist, contains('AgoraSecureStorageKeychainSynchronizable'));
    expect(iosPlist, contains('AgoraSecureStorageBackupIncluded'));
    expect(iosPlist, isNot(contains('NSAppTransportSecurity')));
  });

  test('Android native lifecycle closes permission and location races', () {
    final location = File(
      'android/app/src/main/kotlin/com/vamsi020/agora_mobile/AgoraLocation.kt',
    ).readAsStringSync();
    final activity = File(
      'android/app/src/main/kotlin/com/vamsi020/agora_mobile/MainActivity.kt',
    ).readAsStringSync();

    expect(location, contains('activity.requestPermissions'));
    expect(location, contains('onRequestPermissionsResult'));
    expect(location, contains('SystemClock.elapsedRealtime() + TIMEOUT_MS'));
    expect(location, contains('completeOnce'));
    expect(location, contains('onActivityDestroyed'));
    expect(location, contains('removeUpdates'));
    expect(location, contains('requestCode != LOCATION_PERMISSION_REQUEST'));
    expect(location, isNot(contains(['ACCESS_', 'FINE_LOCATION'].join())));
    expect(
      location,
      isNot(contains(['ACCESS_', 'BACKGROUND_LOCATION'].join())),
    );
    expect(activity, contains('location.onRequestPermissionsResult'));
    expect(activity, contains('location.onActivityDestroyed()'));
  });

  test('iOS native lifecycle closes authorization and shield races', () {
    final adapters = File(
      'ios/Runner/AgoraNativeAdapters.swift',
    ).readAsStringSync();
    final project = File(
      'ios/Runner.xcodeproj/project.pbxproj',
    ).readAsStringSync();
    final sceneDelegate = File(
      'ios/Runner/SceneDelegate.swift',
    ).readAsStringSync();

    expect(
      adapters,
      contains('locationCompletion = AgoraOneShotCompletion(result)'),
    );
    expect(
      adapters,
      contains(
        'startLocationDeadline()\n    switch CLLocationManager.authorizationStatus()',
      ),
    );
    expect(adapters, contains('Timer(timeInterval: 10'));
    expect(adapters, contains('RunLoop.main.add(timer, forMode: .common)'));
    expect(adapters, contains('guard Date() < deadline'));
    expect(adapters, contains('AgoraAppSwitchShield.shared.prepare()'));
    expect(
      adapters,
      isNot(contains('DispatchQueue.main.async { AgoraAppSwitchShield')),
    );
    expect(adapters, contains('guard enabled, let window, let shield'));
    expect(
      sceneDelegate,
      contains('AgoraAppSwitchShield.shared.apply(to: window)'),
    );
    expect(project, contains('AgoraNativeAdapters.swift in Sources'));
    expect(project, contains('AgoraOneShotCompletion.swift in Sources'));
  });

  test('compile-time config is the only API origin input', () {
    final config = File('lib/config/agora_config.dart').readAsStringSync();
    expect(config, contains("String.fromEnvironment('AGORA_API_BASE_URL')"));
    expect(
      config,
      isNot(contains(['fromEnvironment(', "'AGORA", '_HMAC'].join())),
    );
  });
}
