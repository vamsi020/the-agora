// ignore_for_file: deprecated_member_use
// Flutter 3.50 retains material.dart while announcing its future replacement.
import 'package:flutter/material.dart';

import 'agora_colors.dart';
import 'agora_spacing.dart';
import 'agora_typography.dart';

/// Creates the custom Field Notes theme without adopting Material's visual
/// defaults. Motion is normalized centrally so feature screens cannot bypass it.
ThemeData agoraTheme({
  required Brightness brightness,
  bool reducedMotion = false,
}) {
  final colors = brightness == Brightness.dark
      ? AgoraColors.dark
      : AgoraColors.light;
  final scheme = ColorScheme(
    brightness: brightness,
    primary: colors.civicTeal,
    onPrimary: colors.onCivicTeal,
    secondary: colors.amber,
    onSecondary: colors.primaryText,
    error: colors.error,
    onError: colors.surface,
    surface: colors.surface,
    onSurface: colors.primaryText,
    outline: colors.border,
  );
  final duration = reducedMotion
      ? AgoraSpacing.instantDuration
      : AgoraSpacing.standardDuration;

  return ThemeData(
    useMaterial3: false,
    brightness: brightness,
    colorScheme: scheme,
    scaffoldBackgroundColor: colors.background,
    canvasColor: colors.background,
    cardColor: colors.surface,
    dividerColor: colors.border,
    focusColor: colors.civicTeal,
    splashFactory: NoSplash.splashFactory,
    splashColor: Colors.transparent,
    hoverColor: colors.civicTeal.withValues(alpha: 0.08),
    disabledColor: colors.mutedText,
    extensions: <ThemeExtension<dynamic>>[
      AgoraThemeTokens(colors: colors, motionDuration: duration),
    ],
    pageTransitionsTheme: PageTransitionsTheme(
      builders: {
        for (final platform in TargetPlatform.values)
          platform: const _AgoraPageTransitionBuilder(),
      },
    ),
    textTheme: TextTheme(
      displaySmall: AgoraTypography.display.copyWith(color: colors.primaryText),
      headlineMedium: AgoraTypography.heading.copyWith(
        color: colors.primaryText,
      ),
      headlineSmall: AgoraTypography.subheading.copyWith(
        color: colors.primaryText,
      ),
      bodyLarge: AgoraTypography.body.copyWith(color: colors.primaryText),
      bodyMedium: AgoraTypography.body.copyWith(color: colors.primaryText),
      bodySmall: AgoraTypography.caption.copyWith(color: colors.mutedText),
      labelLarge: AgoraTypography.button.copyWith(color: colors.primaryText),
    ),
    cardTheme: const CardThemeData(
      elevation: 0,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.all(
          Radius.circular(AgoraSpacing.cardRadius),
        ),
      ),
    ),
    visualDensity: VisualDensity.standard,
    materialTapTargetSize: MaterialTapTargetSize.padded,
  );
}

/// Theme extension accessed by shared Field Notes primitives.
@immutable
class AgoraThemeTokens extends ThemeExtension<AgoraThemeTokens> {
  const AgoraThemeTokens({required this.colors, required this.motionDuration});

  final AgoraColors colors;
  final Duration motionDuration;

  @override
  AgoraThemeTokens copyWith({AgoraColors? colors, Duration? motionDuration}) {
    return AgoraThemeTokens(
      colors: colors ?? this.colors,
      motionDuration: motionDuration ?? this.motionDuration,
    );
  }

  @override
  AgoraThemeTokens lerp(AgoraThemeTokens? other, double t) {
    if (other == null) return this;
    return AgoraThemeTokens(
      colors: t < 0.5 ? colors : other.colors,
      motionDuration: t < 0.5 ? motionDuration : other.motionDuration,
    );
  }
}

class _AgoraPageTransitionBuilder extends PageTransitionsBuilder {
  const _AgoraPageTransitionBuilder();

  @override
  Widget buildTransitions<T>(
    PageRoute<T>? route,
    BuildContext context,
    Animation<double> animation,
    Animation<double> secondaryAnimation,
    Widget child,
  ) {
    final tokens = Theme.of(context).extension<AgoraThemeTokens>()!;
    if (tokens.motionDuration == Duration.zero) return child;
    return FadeTransition(opacity: animation, child: child);
  }
}
