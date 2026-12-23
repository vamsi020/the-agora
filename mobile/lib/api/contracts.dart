import 'package:flutter/foundation.dart';

import '../core/text_contract.dart';

@immutable
final class RegionCatalogDto {
  factory RegionCatalogDto.fromJson(Map<String, Object?> json) {
    _requireExactKeys(json, const {'catalog_version', 'regions'});
    final rawRegions = json['regions'];
    if (rawRegions is! List<Object?>) {
      throw const FormatException('regions must be an array');
    }
    return RegionCatalogDto(
      catalogVersion: positiveInt(json['catalog_version'], 'catalog_version'),
      regions: List<RegionDto>.unmodifiable(
        rawRegions.map((value) => RegionDto.fromJson(_object(value, 'region'))),
      ),
    );
  }

  const RegionCatalogDto({required this.catalogVersion, required this.regions});

  final int catalogVersion;
  final List<RegionDto> regions;
}

@immutable
final class RegionDto {
  factory RegionDto.fromJson(Map<String, Object?> json) {
    _requireExactKeys(json, const {'code', 'name'});
    return RegionDto(
      code: isoCountry(json['code'], 'code'),
      name: nonEmptyString(json['name'], 'name'),
    );
  }

  const RegionDto({required this.code, required this.name});

  final String code;
  final String name;
}

@immutable
final class ResolvedRegionDto {
  factory ResolvedRegionDto.fromJson(Map<String, Object?> json) {
    _requireExactKeys(json, const {'region_code', 'catalog_version'});
    return ResolvedRegionDto(
      regionCode: isoCountry(json['region_code'], 'region_code'),
      catalogVersion: positiveInt(json['catalog_version'], 'catalog_version'),
    );
  }

  const ResolvedRegionDto({
    required this.regionCode,
    required this.catalogVersion,
  });

  final String regionCode;
  final int catalogVersion;
}

@immutable
final class AnonymousSessionDto {
  factory AnonymousSessionDto.fromJson(Map<String, Object?> json) {
    _requireExactKeys(json, const {'token', 'expires_at', 'week_start'});
    final expiresAt = DateTime.tryParse(
      nonEmptyString(json['expires_at'], 'expires_at'),
    );
    if (expiresAt == null || !expiresAt.isUtc) {
      throw const FormatException('expires_at must be a UTC timestamp');
    }
    return AnonymousSessionDto(
      token: nonEmptyString(json['token'], 'token'),
      expiresAt: expiresAt,
      weekStart: isoDate(json['week_start'], 'week_start'),
    );
  }

  const AnonymousSessionDto({
    required this.token,
    required this.expiresAt,
    required this.weekStart,
  });

  final String token;
  final DateTime expiresAt;
  final DateTime weekStart;
}

@immutable
final class SubmissionRequestDto {
  SubmissionRequestDto({
    required String submissionId,
    required String text,
    required String regionCode,
    required int regionCatalogVersion,
  }) : submissionId = canonicalUuidV4(submissionId, 'submission_id'),
       text = normalizedReflection(text),
       regionCode = isoCountry(regionCode, 'region_code'),
       regionCatalogVersion = positiveInt(
         regionCatalogVersion,
         'region_catalog_version',
       );

  final String submissionId;
  final String text;
  final String regionCode;
  final int regionCatalogVersion;

  Map<String, Object> toJson() => <String, Object>{
    'submission_id': submissionId,
    'text': text,
    'region_code': regionCode,
    'region_catalog_version': regionCatalogVersion,
  };
}

@immutable
final class ReceiptDto {
  factory ReceiptDto.fromJson(Map<String, Object?> json) {
    _requireExactKeys(json, const {'submission_id', 'week_start', 'status'});
    final status = ReceiptStatus.tryParse(
      nonEmptyString(json['status'], 'status'),
    );
    if (status == null) {
      throw const FormatException('receipt status is invalid');
    }
    return ReceiptDto(
      submissionId: canonicalUuidV4(json['submission_id'], 'submission_id'),
      weekStart: isoDate(json['week_start'], 'week_start'),
      status: status,
    );
  }

  const ReceiptDto({
    required this.submissionId,
    required this.weekStart,
    required this.status,
  });

  final String submissionId;
  final DateTime weekStart;
  final ReceiptStatus status;
}

enum ReceiptStatus {
  accepted;

  static ReceiptStatus? tryParse(String value) =>
      value == 'accepted' ? accepted : null;
}

@immutable
final class ProblemDto {
  factory ProblemDto.fromJson(Map<String, Object?> json) {
    const required = {'type', 'title', 'status', 'detail', 'code', 'instance'};
    _requireOnlyKeys(json, required, optional: const {'errors'});
    if (!required.every(json.containsKey)) {
      throw const FormatException(
        'problem response is missing required fields',
      );
    }
    final rawErrors = json.containsKey('errors')
        ? json['errors']
        : const <Object?>[];
    if (rawErrors is! List<Object?>) {
      throw const FormatException('errors must be an array');
    }
    return ProblemDto(
      type: nonEmptyString(json['type'], 'type'),
      title: nonEmptyString(json['title'], 'title'),
      status: positiveInt(json['status'], 'status'),
      detail: nonEmptyString(json['detail'], 'detail'),
      code: nonEmptyString(json['code'], 'code'),
      instance: nonEmptyString(json['instance'], 'instance'),
      errors: List<ProblemFieldDto>.unmodifiable(
        rawErrors.map(
          (value) => ProblemFieldDto.fromJson(_object(value, 'error')),
        ),
      ),
    );
  }

  const ProblemDto({
    required this.type,
    required this.title,
    required this.status,
    required this.detail,
    required this.code,
    required this.instance,
    this.errors = const <ProblemFieldDto>[],
  });

  final String type;
  final String title;
  final int status;
  final String detail;
  final String code;
  final String instance;
  final List<ProblemFieldDto> errors;
}

@immutable
final class ProblemFieldDto {
  factory ProblemFieldDto.fromJson(Map<String, Object?> json) {
    _requireOnlyKeys(json, const {'field', 'code'}, optional: const {'status'});
    if (!json.containsKey('field') || !json.containsKey('code')) {
      throw const FormatException('problem field is missing required fields');
    }
    if (json.containsKey('status')) {
      positiveInt(json['status'], 'status');
    }
    return ProblemFieldDto(
      field: nonEmptyString(json['field'], 'field'),
      code: nonEmptyString(json['code'], 'code'),
    );
  }

  const ProblemFieldDto({required this.field, required this.code});

  final String field;
  final String code;
}

Map<String, Object?> _object(Object? value, String label) {
  if (value is! Map<String, Object?>) {
    throw FormatException('$label must be an object');
  }
  return value;
}

void _requireExactKeys(Map<String, Object?> json, Set<String> expected) {
  _requireOnlyKeys(json, expected);
  if (json.length != expected.length) {
    throw FormatException(
      'response must contain exactly ${expected.join(', ')}',
    );
  }
}

void _requireOnlyKeys(
  Map<String, Object?> json,
  Set<String> required, {
  Set<String> optional = const {},
}) {
  final unknown = json.keys.toSet().difference(required.union(optional));
  if (unknown.isNotEmpty) {
    throw FormatException('response contains unknown field ${unknown.first}');
  }
}
