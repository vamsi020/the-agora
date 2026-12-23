import 'package:agora_mobile/core/platform_adapters.dart';
import 'package:agora_mobile/core/ports.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  const secureChannel = MethodChannel(SecureStorageChannel.name);
  const locationChannel = MethodChannel(LocationChannel.name);
  const protectionChannel = MethodChannel(ScreenProtectionChannel.name);
  final messenger =
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;

  tearDown(() {
    messenger.setMockMethodCallHandler(secureChannel, null);
    messenger.setMockMethodCallHandler(locationChannel, null);
    messenger.setMockMethodCallHandler(protectionChannel, null);
  });

  test(
    'secure adapter sends exact typed keys and decodes region JSON',
    () async {
      final calls = <MethodCall>[];
      messenger.setMockMethodCallHandler(secureChannel, (call) async {
        calls.add(call);
        if (call.method == 'read' &&
            call.arguments['key'] == 'region_preference') {
          return '{"region_code":"CA","catalog_version":7}';
        }
        return null;
      });
      const adapter = AgoraMethodChannelSecureStorage();

      expect(
        await adapter.getRegionPreference(),
        isA<StoredRegionPreference>(),
      );
      await adapter.setRegionPreference(
        const StoredRegionPreference(regionCode: 'US', catalogVersion: 8),
      );
      await adapter.clearPendingReceipt();

      expect(calls.map((call) => call.arguments['key']), [
        'region_preference',
        'region_preference',
        'pending_receipt',
      ]);
      expect(
        calls[1].arguments['value'],
        '{"region_code":"US","catalog_version":8}',
      );
    },
  );

  test(
    'secure adapter converts malformed values and native failures safely',
    () async {
      messenger.setMockMethodCallHandler(secureChannel, (call) async => 'bad');
      const adapter = AgoraMethodChannelSecureStorage();

      await expectLater(
        adapter.getRegionPreference(),
        throwsA(isA<PlatformAdapterException>()),
      );

      messenger.setMockMethodCallHandler(secureChannel, (call) async {
        throw PlatformException(code: 'secure_storage_failed', message: 'safe');
      });
      await expectLater(
        adapter.setPendingReceipt('id'),
        throwsA(
          isA<PlatformAdapterException>().having(
            (error) => error.code,
            'code',
            'secure_storage_failed',
          ),
        ),
      );
    },
  );

  test(
    'location adapter returns one bounded coordinate pair and maps failures',
    () async {
      messenger.setMockMethodCallHandler(locationChannel, (call) async {
        expect(call.method, LocationChannel.requestSingleCoarseFix);
        return {'latitude': 45.5, 'longitude': -73.6};
      });
      const adapter = AgoraMethodChannelLocation();
      final fix = await adapter.requestSingleCoarseFix();
      expect((fix.latitude, fix.longitude), (45.5, -73.6));

      messenger.setMockMethodCallHandler(locationChannel, (call) async {
        throw PlatformException(code: 'location_timeout');
      });
      await expectLater(
        adapter.requestSingleCoarseFix(),
        throwsA(
          isA<PlatformAdapterException>().having(
            (error) => error.code,
            'code',
            'location_timeout',
          ),
        ),
      );
    },
  );

  test(
    'location adapter invokes one native coarse request and maps interruption',
    () async {
      final methods = <String>[];
      messenger.setMockMethodCallHandler(locationChannel, (call) async {
        methods.add(call.method);
        throw PlatformException(code: 'location_permission_denied');
      });
      const adapter = AgoraMethodChannelLocation();

      await expectLater(
        adapter.requestSingleCoarseFix(),
        throwsA(
          isA<PlatformAdapterException>().having(
            (error) => error.code,
            'code',
            'location_permission_denied',
          ),
        ),
      );
      expect(methods, [LocationChannel.requestSingleCoarseFix]);

      messenger.setMockMethodCallHandler(locationChannel, (call) async {
        throw PlatformException(code: 'location_cancelled');
      });
      await expectLater(
        adapter.requestSingleCoarseFix(),
        throwsA(
          isA<PlatformAdapterException>().having(
            (error) => error.code,
            'code',
            'location_cancelled',
          ),
        ),
      );
    },
  );

  test('location adapter rejects malformed native coordinates', () async {
    messenger.setMockMethodCallHandler(locationChannel, (call) async {
      return {'latitude': 91.0, 'longitude': 0.0};
    });
    await expectLater(
      const AgoraMethodChannelLocation().requestSingleCoarseFix(),
      throwsA(isA<PlatformAdapterException>()),
    );
  });

  test('screen protection delegates lifecycle changes', () async {
    final methods = <String>[];
    messenger.setMockMethodCallHandler(protectionChannel, (call) async {
      methods.add(call.method);
      return null;
    });
    const adapter = AgoraMethodChannelScreenProtection();
    await adapter.protectSensitiveSurface();
    await Future<void>.delayed(Duration.zero);
    await adapter.clearProtection();
    expect(methods, ['protect', 'clear']);
    expect(methods.indexOf('protect'), lessThan(methods.indexOf('clear')));
  });
}
