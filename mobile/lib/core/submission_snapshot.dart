import 'dart:convert';

import 'package:flutter/foundation.dart';

import '../api/contracts.dart';
import 'text_contract.dart';

/// The normalized bytes frozen at confirmation for an idempotent attempt.
///
/// Raw and normalized reflection text is intentionally confined to memory and
/// must never be passed to a persistent port. Retry callers use [requestBytes]
/// so payload identity cannot drift with mutable editor state.
@immutable
final class NormalizedSubmissionSnapshot {
  factory NormalizedSubmissionSnapshot({
    required String submissionId,
    required String normalizedText,
    required String regionCode,
    required int regionCatalogVersion,
  }) {
    final request = SubmissionRequestDto(
      submissionId: submissionId,
      text: normalizedReflection(normalizedText),
      regionCode: regionCode,
      regionCatalogVersion: regionCatalogVersion,
    );
    final bytes = Uint8List.fromList(utf8.encode(jsonEncode(request.toJson())));
    return NormalizedSubmissionSnapshot._(
      request: request,
      requestBytes: List<int>.unmodifiable(bytes),
    );
  }

  const NormalizedSubmissionSnapshot._({
    required this.request,
    required this.requestBytes,
  });

  final SubmissionRequestDto request;
  final List<int> requestBytes;

  String get submissionId => request.submissionId;
  String get normalizedText => request.text;
  String get regionCode => request.regionCode;
  int get regionCatalogVersion => request.regionCatalogVersion;

  SubmissionRequestDto toRequest() => request;

  static String normalize(String value) => normalizedReflection(value);
}
