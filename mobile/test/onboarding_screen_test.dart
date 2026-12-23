// Flutter 3.50 retains material.dart while announcing its future replacement.
// ignore_for_file: deprecated_member_use
import 'package:agora_mobile/api/contracts.dart';
import 'package:agora_mobile/core/fake_adapters.dart';
import 'package:agora_mobile/core/platform_adapters.dart';
import 'package:agora_mobile/core/ports.dart';
import 'package:agora_mobile/design/agora_design.dart';
import 'package:agora_mobile/features/onboarding/onboarding_controller.dart';
import 'package:agora_mobile/features/onboarding/onboarding_screen.dart';
import 'package:agora_mobile/features/onboarding/region_catalog.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'onboarding_controller_test.dart' show TestAssetBundle;

void main() {
  for (final brightness in Brightness.values) {
    for (final scale in <double>[1, 2]) {
      testWidgets(
        'onboarding $brightness ${scale.toStringAsFixed(0)}00% is operable',
        (tester) async {
          await tester.binding.setSurfaceSize(const Size(320, 640));
          addTearDown(() => tester.binding.setSurfaceSize(null));
          final location = FakeLocation(
            error: const PlatformAdapterException(
              'permission_denied',
              'denied',
            ),
          );
          final controller = _controller(location: location);
          await controller.initialize();
          await tester.pumpWidget(_app(controller, brightness, scale));

          expect(location.requestCount, 0);
          expect(
            find.text('Individual reflections never appear in a public feed.'),
            findsOneWidget,
          );
          expect(find.text('Use approximate location'), findsOneWidget);
          expect(find.text('Choose country manually'), findsOneWidget);
          final approximate = find.text('Use approximate location');
          await tester.ensureVisible(approximate);
          await tester.tap(approximate);
          await tester.pumpAndSettle();
          expect(
            location.requestCount,
            0,
            reason: 'The rationale must precede permission.',
          );
          expect(
            find.text('Continue with approximate location'),
            findsOneWidget,
          );

          final continueAction = find.text(
            'Continue with approximate location',
          );
          await tester.ensureVisible(continueAction);
          await tester.tap(continueAction);
          await tester.pumpAndSettle();
          expect(location.requestCount, 1);
          expect(controller.step, OnboardingStep.manual);
          expect(find.text(manualFallbackMessage), findsOneWidget);
          expect(tester.takeException(), isNull);

          final canada = find.byKey(const ValueKey('country-CA'));
          await tester.ensureVisible(canada);
          await tester.pumpAndSettle();
          final handle = tester.ensureSemantics();
          expect(
            tester.getSemantics(canada),
            matchesSemantics(
              isButton: true,
              hasEnabledState: true,
              isEnabled: true,
            ),
          );
          handle.dispose();
        },
      );
    }
  }

  testWidgets('manual country search works offline and exposes a 48dp action', (
    tester,
  ) async {
    final storage = FakeSecureStorage();
    final controller = _controller(
      storage: storage,
      catalogError: StateError('offline'),
    );
    await controller.initialize();
    await tester.pumpWidget(_app(controller, Brightness.light, 1));

    final manualAction = find.text('Choose country manually');
    await tester.ensureVisible(manualAction);
    await tester.tap(manualAction);
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const Key('country-search')), 'US');
    await tester.pump();
    expect(find.byKey(const ValueKey('country-CA')), findsNothing);
    expect(find.byKey(const ValueKey('country-US')), findsOneWidget);
    expect(
      tester.getSize(find.byKey(const ValueKey('country-US'))).height,
      greaterThanOrEqualTo(48),
    );

    final unitedStates = find.byKey(const ValueKey('country-US'));
    await tester.ensureVisible(unitedStates);
    await tester.tap(unitedStates);
    await tester.pumpAndSettle();
    expect(controller.step, OnboardingStep.ready);
    expect((await storage.getRegionPreference())?.regionCode, 'US');
  });

  testWidgets(
    'secure storage failure has retry semantics and no plaintext alternative',
    (tester) async {
      final controller = _controller(storage: _FailingStorage());
      await controller.initialize();
      await tester.pumpWidget(_app(controller, Brightness.dark, 2));
      await tester.ensureVisible(find.text('Choose country manually'));
      await tester.tap(find.text('Choose country manually'));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.byKey(const ValueKey('country-CA')));
      await tester.tap(find.byKey(const ValueKey('country-CA')));
      await tester.pumpAndSettle();

      expect(
        find.bySemanticsLabel(
          'Error. Agora cannot continue safely. Agora could not save your country securely. No unencrypted copy was saved.',
        ),
        findsOneWidget,
      );
      expect(find.text('Retry'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );
}

OnboardingController _controller({
  LocationPort? location,
  SecureStoragePort? storage,
  Object? catalogError,
}) => OnboardingController(
  storage: storage ?? FakeSecureStorage(),
  location:
      location ??
      FakeLocation(fix: const LocationFix(latitude: 1, longitude: 2)),
  api: _Api(catalogError: catalogError),
  catalogStore: RegionCatalogStore(bundle: TestAssetBundle()),
);

Widget _app(
  OnboardingController controller,
  Brightness brightness,
  double scale,
) => MaterialApp(
  theme: agoraTheme(brightness: brightness, reducedMotion: true),
  builder: (context, child) => MediaQuery(
    data: MediaQuery.of(context).copyWith(textScaler: TextScaler.linear(scale)),
    child: child!,
  ),
  home: OnboardingScreen(controller: controller),
);

final class _Api implements AgoraApiPort {
  _Api({this.catalogError});
  final Object? catalogError;

  @override
  Future<RegionCatalogDto> getRegions() async {
    if (catalogError != null) throw catalogError!;
    return const RegionCatalogDto(
      catalogVersion: 1,
      regions: [
        RegionDto(code: 'CA', name: 'Canada'),
        RegionDto(code: 'US', name: 'United States'),
      ],
    );
  }

  @override
  Future<ResolvedRegionDto> resolveRegion(
    double latitude,
    double longitude,
  ) async => const ResolvedRegionDto(regionCode: 'CA', catalogVersion: 1);
  @override
  Future<AnonymousSessionDto> createAnonymousSession() =>
      throw UnimplementedError();
  @override
  Future<ReceiptDto> submit(
    SubmissionRequestDto request, {
    required String bearerToken,
  }) => throw UnimplementedError();
  @override
  Future<ReceiptDto> getReceipt(String submissionId) =>
      throw UnimplementedError();
}

final class _FailingStorage implements SecureStoragePort {
  @override
  Future<StoredRegionPreference?> getRegionPreference() async => null;
  @override
  Future<void> setRegionPreference(StoredRegionPreference preference) async =>
      throw StateError('failed');
  @override
  Future<void> clearRegionPreference() async {}
  @override
  Future<String?> getPendingReceipt() async => null;
  @override
  Future<void> setPendingReceipt(String submissionId) async {}
  @override
  Future<void> clearPendingReceipt() async {}
}
