import 'package:flutter/foundation.dart';
import 'package:flutter/painting.dart';

/// Immutable semantic color roles for the custom Agora Field Notes system.
@immutable
final class AgoraColors {
  const AgoraColors._({
    required this.background,
    required this.surface,
    required this.primaryText,
    required this.mutedText,
    required this.civicTeal,
    required this.amber,
    required this.error,
    required this.border,
  });

  static const light = AgoraColors._(
    background: Color(0xFFF7F3EA),
    surface: Color(0xFFFFFDF8),
    primaryText: Color(0xFF17242B),
    mutedText: Color(0xFF5D6A70),
    civicTeal: Color(0xFF0F6B5C),
    amber: Color(0xFFD88A2D),
    error: Color(0xFFA43B3B),
    border: Color(0xFFD8D2C4),
  );

  static const dark = AgoraColors._(
    background: Color(0xFF111A1D),
    surface: Color(0xFF182428),
    primaryText: Color(0xFFF2EEE5),
    mutedText: Color(0xFFA8B4B8),
    civicTeal: Color(0xFF63C5B2),
    amber: Color(0xFFE5AA5B),
    error: Color(0xFFF0A3A3),
    border: Color(0xFF334248),
  );

  final Color background;
  final Color surface;
  final Color primaryText;
  final Color mutedText;
  final Color civicTeal;
  final Color amber;
  final Color error;
  final Color border;

  /// Text shown on teal-filled controls, selected for its contrast pairing.
  Color get onCivicTeal => Color.lerp(background, surface, 0.5)!;
}
