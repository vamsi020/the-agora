import 'package:flutter/painting.dart';

/// Type roles for Source Serif 4 displays and Inter interface copy.
///
/// The named families fall back to platform sans/serif while approved font
/// binaries are not yet checked in; the geometry and weights remain stable.
abstract final class AgoraTypography {
  static const displayFamily = 'Source Serif 4';
  static const bodyFamily = 'Inter';

  static const display = TextStyle(
    fontFamily: displayFamily,
    fontSize: 32,
    height: 40 / 32,
    fontWeight: FontWeight.w600,
  );
  static const heading = TextStyle(
    fontFamily: displayFamily,
    fontSize: 24,
    height: 32 / 24,
    fontWeight: FontWeight.w600,
  );
  static const subheading = TextStyle(
    fontFamily: displayFamily,
    fontSize: 20,
    height: 28 / 20,
    fontWeight: FontWeight.w600,
  );
  static const body = TextStyle(
    fontFamily: bodyFamily,
    fontSize: 16,
    height: 24 / 16,
    fontWeight: FontWeight.w400,
  );
  static const caption = TextStyle(
    fontFamily: bodyFamily,
    fontSize: 14,
    height: 20 / 14,
    fontWeight: FontWeight.w400,
  );
  static const button = TextStyle(
    fontFamily: bodyFamily,
    fontSize: 16,
    height: 20 / 16,
    fontWeight: FontWeight.w600,
  );
}
