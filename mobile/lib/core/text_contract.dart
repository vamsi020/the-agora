import 'package:unorm_dart/unorm_dart.dart' as unorm;

String normalizedReflection(Object? value) {
  if (value is! String) {
    throw const FormatException('text must be a string');
  }
  final normalized = unorm
      .nfc(value)
      .replaceAll('\r\n', '\n')
      .replaceAll('\r', '\n')
      .trim();
  if (normalized.isEmpty || normalized.runes.length > 2000) {
    throw const FormatException(
      'text must contain 1-2000 Unicode code points after normalization',
    );
  }
  for (final rune in normalized.runes) {
    final isAllowedWhitespace = rune == 0x09 || rune == 0x0a;
    if ((rune < 0x20 && !isAllowedWhitespace) ||
        (rune >= 0x7f && rune <= 0x9f)) {
      throw const FormatException(
        'text contains a forbidden control character',
      );
    }
  }
  return normalized;
}

String canonicalUuidV4(Object? value, String field) {
  final text = nonEmptyString(value, field);
  if (!RegExp(
    r'^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$',
  ).hasMatch(text)) {
    throw FormatException('$field must be a canonical lowercase UUIDv4');
  }
  return text;
}

String isoCountry(Object? value, String field) {
  final text = nonEmptyString(value, field);
  if (!RegExp(r'^[A-Z]{2}$').hasMatch(text)) {
    throw FormatException('$field must be ISO alpha-2');
  }
  return text;
}

int positiveInt(Object? value, String field) {
  if (value is! int || value <= 0) {
    throw FormatException('$field must be a positive integer');
  }
  return value;
}

String nonEmptyString(Object? value, String field) {
  if (value is! String || value.isEmpty) {
    throw FormatException('$field must be a non-empty string');
  }
  return value;
}

DateTime isoDate(Object? value, String field) {
  final text = nonEmptyString(value, field);
  if (!RegExp(r'^\d{4}-\d{2}-\d{2}$').hasMatch(text)) {
    throw FormatException('$field must be an ISO date');
  }
  final parsed = DateTime.tryParse(text);
  if (parsed == null || parsed.toIso8601String().substring(0, 10) != text) {
    throw FormatException('$field must be an ISO date');
  }
  return DateTime.utc(parsed.year, parsed.month, parsed.day);
}
