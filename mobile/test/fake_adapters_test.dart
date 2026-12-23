import 'package:agora_mobile/core/fake_adapters.dart';
import 'package:agora_mobile/core/ports.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('secure fake implements only typed storage behavior', () async {
    final storage = FakeSecureStorage();
    const region = StoredRegionPreference(regionCode: 'CA', catalogVersion: 4);
    await storage.setRegionPreference(region);
    await storage.setPendingReceipt('submission-id');
    expect(await storage.getRegionPreference(), same(region));
    expect(await storage.getPendingReceipt(), 'submission-id');
    await storage.clearRegionPreference();
    await storage.clearPendingReceipt();
    expect(await storage.getRegionPreference(), isNull);
    expect(await storage.getPendingReceipt(), isNull);
  });

  test('location fake is explicit, one-request, and replaceable', () async {
    const fix = LocationFix(latitude: 1, longitude: 2);
    final location = FakeLocation(fix: fix);
    expect(await location.requestSingleCoarseFix(), same(fix));
    expect(location.requestCount, 1);
    location.setResult(error: const FormatException('denied'));
    await expectLater(location.requestSingleCoarseFix(), throwsFormatException);
    location.setResult(fix: const LocationFix(latitude: 3, longitude: 4));
    expect((await location.requestSingleCoarseFix()).latitude, 3);
  });

  test('screen protection fake tracks sensitive surface state', () async {
    final protection = FakeScreenProtection();
    await protection.protectSensitiveSurface();
    expect(protection.isProtected, isTrue);
    await protection.clearProtection();
    expect(protection.isProtected, isFalse);
  });
}
