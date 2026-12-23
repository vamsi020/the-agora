import 'dart:convert';

import 'package:agora_mobile/api/contracts.dart';

const syntheticApiFixtures = <String, Object>{
  'regions': {
    'catalog_version': 1,
    'regions': [
      {'code': 'CA', 'name': 'Canada'},
      {'code': 'US', 'name': 'United States'},
    ],
  },
  'resolved_region': {'region_code': 'CA', 'catalog_version': 1},
  'session': {
    'token': 'synthetic-anonymous-token',
    'expires_at': '2030-01-01T12:15:00Z',
    'week_start': '2029-12-31',
  },
  'receipt': {
    'submission_id': '00000000-0000-4000-8000-000000000001',
    'week_start': '2029-12-31',
    'status': 'accepted',
  },
  'problem': {
    'type': 'urn:agora:problem:validation',
    'title': 'Validation failed',
    'status': 400,
    'detail': 'The request is invalid.',
    'code': 'VALIDATION_ERROR',
    'instance': 'synthetic-request-id',
    'errors': [
      {'field': 'text', 'code': 'length'},
    ],
  },
};

Map<String, Object?> fixture(String name) =>
    jsonDecode(jsonEncode(syntheticApiFixtures[name]!)) as Map<String, Object?>;

String syntheticReflection() => 'Synthetic civic note about café crossings.';

String syntheticDecomposedReflection() =>
    'Synthetic civic note about cafe\u0301 crossings.';

ReceiptDto syntheticReceipt() => ReceiptDto.fromJson(fixture('receipt'));
