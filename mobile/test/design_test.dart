// ignore_for_file: deprecated_member_use
import 'dart:math' as math;

import 'package:agora_mobile/design/agora_design.dart';
// Flutter 3.50 retains material.dart while announcing its future replacement.
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  group('Agora Field Notes tokens', () {
    for (final brightness in Brightness.values) {
      test('$brightness text pairings meet WCAG contrast', () {
        final colors = brightness == Brightness.dark
            ? AgoraColors.dark
            : AgoraColors.light;
        expect(
          _contrast(colors.primaryText, colors.background),
          greaterThan(4.5),
        );
        expect(_contrast(colors.primaryText, colors.surface), greaterThan(4.5));
        expect(
          _contrast(colors.mutedText, colors.background),
          greaterThan(4.5),
        );
        expect(_contrast(colors.mutedText, colors.surface), greaterThan(4.5));
        expect(
          _contrast(colors.onCivicTeal, colors.civicTeal),
          greaterThan(4.5),
        );
        expect(_contrast(colors.error, colors.surface), greaterThan(4.5));
        expect(_contrast(colors.civicTeal, colors.surface), greaterThan(3));
        expect(_contrast(colors.border, colors.surface), lessThan(3));
      });
    }

    test('reduced motion changes all standard motion to zero', () {
      expect(
        agoraTheme(
          brightness: Brightness.light,
        ).extension<AgoraThemeTokens>()!.motionDuration,
        const Duration(milliseconds: 160),
      );
      expect(
        agoraTheme(
          brightness: Brightness.light,
          reducedMotion: true,
        ).extension<AgoraThemeTokens>()!.motionDuration,
        Duration.zero,
      );
    });
  });

  group('Agora shared primitives', () {
    for (final brightness in Brightness.values) {
      for (final scale in <double>[1, 2]) {
        testWidgets('$brightness at ${scale.toStringAsFixed(0)}00% is operable', (
          tester,
        ) async {
          await tester.binding.setSurfaceSize(const Size(320, 640));
          addTearDown(() => tester.binding.setSurfaceSize(null));
          await tester.pumpWidget(_showcase(brightness, scale));

          expect(tester.takeException(), isNull);
          final pageFinder = find.byType(ConstrainedBox).evaluate().first;
          expect(tester.getSize(find.byWidget(pageFinder.widget)).width, 320);
          final button = find.byType(AgoraButton).first;
          final rect = tester.getRect(button);
          expect(rect.height, greaterThanOrEqualTo(48));
          expect(rect.width, lessThanOrEqualTo(272));
          expect(
            find.bySemanticsLabel(
              'Error. Something went wrong. Please try again.',
            ),
            findsOneWidget,
          );
          expect(
            find.bySemanticsLabel(
              'Privacy protected. Summary withheld. Not enough reflections yet.',
            ),
            findsOneWidget,
          );

          final handle = tester.ensureSemantics();
          expect(
            tester.getSemantics(button),
            matchesSemantics(
              isButton: true,
              hasEnabledState: true,
              isEnabled: true,
            ),
          );
          handle.dispose();
        });
      }
    }

    for (final brightness in Brightness.values) {
      testWidgets('$brightness focus renders a stable high-contrast ring', (
        tester,
      ) async {
        await tester.pumpWidget(_showcase(brightness, 1));
        final button = find.byType(AgoraButton).first;
        final blurRect = tester.getRect(button);
        final blurContainer = tester.widget<AnimatedContainer>(
          find.descendant(of: button, matching: find.byType(AnimatedContainer)),
        );
        final blurDecoration = blurContainer.decoration! as BoxDecoration;
        expect(blurDecoration.color, Colors.transparent);

        await tester.sendKeyEvent(LogicalKeyboardKey.tab);
        await tester.pumpAndSettle();
        final focusRect = tester.getRect(button);
        final focusContainer = tester.widget<AnimatedContainer>(
          find.descendant(of: button, matching: find.byType(AnimatedContainer)),
        );
        final focusDecoration = focusContainer.decoration! as BoxDecoration;
        final colors = brightness == Brightness.dark
            ? AgoraColors.dark
            : AgoraColors.light;
        expect(focusRect, blurRect);
        expect(focusDecoration.color, colors.primaryText);
        expect(
          _contrast(focusDecoration.color!, colors.background),
          greaterThanOrEqualTo(3),
        );
        expect(
          _contrast(focusDecoration.color!, colors.surface),
          greaterThanOrEqualTo(3),
        );
        expect(FocusManager.instance.primaryFocus?.context, isNotNull);
        expect(tester.takeException(), isNull);
      });
    }

    testWidgets('state actions preserve button semantics and focus', (
      tester,
    ) async {
      var tapped = false;
      await tester.pumpWidget(
        MaterialApp(
          theme: agoraTheme(brightness: Brightness.light),
          home: Scaffold(
            body: AgoraStateMessage(
              tone: AgoraStateTone.error,
              title: 'Something went wrong',
              message: 'Please try again.',
              action: AgoraButton(
                label: 'Retry',
                onPressed: () => tapped = true,
              ),
            ),
          ),
        ),
      );
      final button = find.byType(AgoraButton);
      final handle = tester.ensureSemantics();
      expect(
        tester.getSemantics(button),
        matchesSemantics(
          isButton: true,
          hasEnabledState: true,
          isEnabled: true,
        ),
      );
      expect(
        find.bySemanticsLabel('Error. Something went wrong. Please try again.'),
        findsOneWidget,
      );
      handle.dispose();

      await tester.sendKeyEvent(LogicalKeyboardKey.tab);
      await tester.pump();
      expect(tester.widget<InkWell>(find.byType(InkWell)).onTap, isNotNull);
      await tester.sendKeyEvent(LogicalKeyboardKey.enter);
      await tester.pump();
      expect(tapped, isTrue);
      expect(tester.takeException(), isNull);
    });

    testWidgets('content is centered and bounded on wide screens', (
      tester,
    ) async {
      await tester.binding.setSurfaceSize(const Size(1000, 800));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      await tester.pumpWidget(_showcase(Brightness.light, 1));
      final constrained = find
          .byWidgetPredicate(
            (widget) =>
                widget is ConstrainedBox &&
                widget.constraints.maxWidth == AgoraSpacing.maximumContentWidth,
          )
          .first;
      final page = tester.getRect(constrained);
      final card = tester.getRect(find.byType(AgoraPaperCard).first);
      expect(page.width, 600);
      expect(page.left, 200);
      expect(card.width, 552);
      expect(card.left, 224);
    });

    for (final brightness in Brightness.values) {
      testWidgets('$brightness narrow 200% golden', (tester) async {
        await tester.binding.setSurfaceSize(const Size(320, 900));
        addTearDown(() => tester.binding.setSurfaceSize(null));
        await tester.pumpWidget(_showcase(brightness, 2));
        const renderer = String.fromEnvironment(
          'AGORA_GOLDEN_FLUTTER',
          defaultValue: '3.38',
        );
        await expectLater(
          find.byType(MaterialApp),
          matchesGoldenFile(
            'goldens/field_notes_${brightness.name}_200_$renderer.png',
          ),
        );
      });
    }
  });
}

Widget _showcase(Brightness brightness, double scale) {
  return MaterialApp(
    theme: agoraTheme(brightness: brightness, reducedMotion: true),
    builder: (context, child) => MediaQuery(
      data: MediaQuery.of(
        context,
      ).copyWith(textScaler: TextScaler.linear(scale)),
      child: child!,
    ),
    home: const Scaffold(
      body: AgoraPage(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            AgoraPaperCard(child: Text('A quiet civic note')),
            SizedBox(height: AgoraSpacing.grid),
            AgoraButton(label: 'Continue', onPressed: _doNothing),
            SizedBox(height: AgoraSpacing.grid),
            AgoraStateMessage(
              tone: AgoraStateTone.error,
              title: 'Something went wrong',
              message: 'Please try again.',
            ),
            SizedBox(height: AgoraSpacing.grid),
            AgoraStateMessage(
              tone: AgoraStateTone.suppressed,
              title: 'Summary withheld',
              message: 'Not enough reflections yet.',
            ),
          ],
        ),
      ),
    ),
  );
}

void _doNothing() {}

double _contrast(Color foreground, Color background) {
  final lighter = math.max(_luminance(foreground), _luminance(background));
  final darker = math.min(_luminance(foreground), _luminance(background));
  return (lighter + 0.05) / (darker + 0.05);
}

double _luminance(Color color) {
  double channel(double value) {
    return value <= 0.04045
        ? value / 12.92
        : math.pow((value + 0.055) / 1.055, 2.4).toDouble();
  }

  return 0.2126 * channel(color.r) +
      0.7152 * channel(color.g) +
      0.0722 * channel(color.b);
}
