import 'dart:convert';

import 'package:agora_mobile/api/contracts.dart';
import 'package:agora_mobile/config/agora_config.dart';
import 'package:agora_mobile/core/secure_storage.dart';
import 'package:agora_mobile/core/submission_snapshot.dart';
import 'package:flutter_test/flutter_test.dart';

import 'fixtures.dart';

void main() {
  test('DTOs accept exact synthetic spec-004 shapes', () {
    expect(RegionCatalogDto.fromJson(fixture('regions')).regions, hasLength(2));
    expect(
      ResolvedRegionDto.fromJson(fixture('resolved_region')).regionCode,
      'CA',
    );
    final session = AnonymousSessionDto.fromJson(fixture('session'));
    expect(session.expiresAt.isUtc, isTrue);
    expect(session.weekStart, DateTime.utc(2029, 12, 31));
    final receipt = ReceiptDto.fromJson(fixture('receipt'));
    expect(receipt.status, ReceiptStatus.accepted);
    expect(receipt.weekStart, DateTime.utc(2029, 12, 31));
    expect(ProblemDto.fromJson(fixture('problem')).errors.single.field, 'text');
  });

  test('every response DTO rejects unknown fields', () {
    final parsers = <String, Object? Function(Map<String, Object?>)>{
      'regions': RegionCatalogDto.fromJson,
      'resolved_region': ResolvedRegionDto.fromJson,
      'session': AnonymousSessionDto.fromJson,
      'receipt': ReceiptDto.fromJson,
      'problem': ProblemDto.fromJson,
    };
    for (final entry in parsers.entries) {
      final json = fixture(entry.key)..['unexpected'] = 'forbidden';
      expect(() => entry.value(json), throwsFormatException);
    }
  });

  test('submission normalization applies NFC before newline and trim', () {
    final composed = NormalizedSubmissionSnapshot.normalize(
      syntheticReflection(),
    );
    final decomposed = NormalizedSubmissionSnapshot.normalize(
      syntheticDecomposedReflection(),
    );
    expect(decomposed, composed);
    expect(
      NormalizedSubmissionSnapshot.normalize('  first\r\nsecond\rthird  '),
      'first\nsecond\nthird',
    );
  });

  test('submission snapshot freezes deterministic UTF-8 request bytes', () {
    final first = NormalizedSubmissionSnapshot(
      submissionId: '00000000-0000-4000-8000-000000000001',
      normalizedText: syntheticDecomposedReflection(),
      regionCode: 'CA',
      regionCatalogVersion: 1,
    );
    final second = NormalizedSubmissionSnapshot(
      submissionId: '00000000-0000-4000-8000-000000000001',
      normalizedText: syntheticReflection(),
      regionCode: 'CA',
      regionCatalogVersion: 1,
    );
    expect(first.requestBytes, second.requestBytes);
    expect(first.requestBytes, isA<List<int>>());
    expect(jsonDecode(utf8.decode(first.requestBytes)), {
      'submission_id': '00000000-0000-4000-8000-000000000001',
      'text': syntheticReflection(),
      'region_code': 'CA',
      'region_catalog_version': 1,
    });
    expect(() => first.requestBytes.add(0), throwsUnsupportedError);
  });

  test(
    'submission DTO validates canonical UUID, region, version, and text',
    () {
      SubmissionRequestDto request() => SubmissionRequestDto(
        submissionId: '00000000-0000-4000-8000-000000000001',
        text: syntheticReflection(),
        regionCode: 'CA',
        regionCatalogVersion: 1,
      );
      expect(request, returnsNormally);
      for (final invalidId in <String>[
        '00000000-0000-4000-8000-00000000000A',
        '00000000000040008000000000000001',
        '00000000-0000-1000-8000-000000000001',
      ]) {
        expect(
          () => SubmissionRequestDto(
            submissionId: invalidId,
            text: 'valid',
            regionCode: 'CA',
            regionCatalogVersion: 1,
          ),
          throwsFormatException,
        );
      }
      expect(
        () => SubmissionRequestDto(
          submissionId: '00000000-0000-4000-8000-000000000001',
          text: 'valid',
          regionCode: 'ca',
          regionCatalogVersion: 1,
        ),
        throwsFormatException,
      );
      expect(
        () => SubmissionRequestDto(
          submissionId: '00000000-0000-4000-8000-000000000001',
          text: 'valid',
          regionCode: 'CA',
          regionCatalogVersion: 0,
        ),
        throwsFormatException,
      );
    },
  );

  test('normalization rejects boundaries and controls', () {
    expect(
      () => NormalizedSubmissionSnapshot.normalize(''),
      throwsFormatException,
    );
    expect(
      () => NormalizedSubmissionSnapshot.normalize('a' * 2001),
      throwsFormatException,
    );
    expect(
      () => NormalizedSubmissionSnapshot.normalize('a\u0000b'),
      throwsFormatException,
    );
    expect(
      () => NormalizedSubmissionSnapshot.normalize('a\u007fb'),
      throwsFormatException,
    );
    expect(
      () => NormalizedSubmissionSnapshot.normalize('a\tb\nc'),
      returnsNormally,
    );
    expect(
      NormalizedSubmissionSnapshot.normalize('😀' * 2000).runes,
      hasLength(2000),
    );
  });

  test('persistent contract contains exactly the current two keys', () {
    expect(
      {SecureStorageKeys.regionPreference, SecureStorageKeys.pendingReceipt},
      {
        'region_preference',
        ['pending_', 'receipt'].join(),
      },
    );
  });

  test(
    'configuration requires explicit platform selection and stays HTTPS',
    () {
      expect(AgoraConfig.androidEmulatorBaseUrl, 'https://10.0.2.2:8443');
      expect(AgoraConfig.iosSimulatorBaseUrl, 'https://127.0.0.1:8443');
      expect(
        AgoraConfig.fromEnvironment(
          platform: AgoraPlatform.android,
          baseUrl: '',
        ).baseUrl.host,
        '10.0.2.2',
      );
      expect(
        AgoraConfig.fromEnvironment(
          platform: AgoraPlatform.ios,
          baseUrl: '',
        ).baseUrl.host,
        '127.0.0.1',
      );
      for (final insecure in <String>[
        'http://localhost:8443',
        'https://example.test/api',
        'https://user@example.test',
      ]) {
        expect(() => AgoraConfig.explicit(insecure), throwsFormatException);
      }
    },
  );
}
