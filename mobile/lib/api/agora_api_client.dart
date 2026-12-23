import 'dart:async';
import 'dart:convert';
import 'dart:io';

import '../config/agora_config.dart';
import '../core/ports.dart';
import '../core/text_contract.dart';
import 'contracts.dart';
import 'session_store.dart';

/// Injectable request boundary used by fake transports and HTTPS fixtures.
abstract interface class AgoraHttpTransport {
  Future<AgoraHttpResponse> send(AgoraHttpRequest request);
  void close({bool force = false});
}

final class AgoraHttpRequest {
  const AgoraHttpRequest({
    required this.method,
    required this.uri,
    required this.headers,
    required this.body,
    required this.timeout,
  });

  final String method;
  final Uri uri;
  final Map<String, String> headers;
  final List<int> body;
  final Duration timeout;
}

final class AgoraHttpResponse {
  const AgoraHttpResponse({
    required this.statusCode,
    required this.headers,
    required this.body,
  });

  final int statusCode;
  final Map<String, String> headers;
  final List<int> body;
}

/// Dart `HttpClient` adapter. Release trust is entirely delegated to platform
/// system roots; this transport deliberately has no certificate bypass hook.
final class DartHttpTransport implements AgoraHttpTransport {
  DartHttpTransport({HttpClient? client}) : _client = client ?? HttpClient();

  final HttpClient _client;

  @override
  Future<AgoraHttpResponse> send(AgoraHttpRequest request) async {
    _client.connectionTimeout = AgoraConfig.connectTimeout;
    return _perform(request).timeout(request.timeout);
  }

  Future<AgoraHttpResponse> _perform(AgoraHttpRequest request) async {
    final httpRequest = await _client.openUrl(request.method, request.uri);
    for (final header in request.headers.entries) {
      httpRequest.headers.set(header.key, header.value);
    }
    if (request.body.isNotEmpty) {
      httpRequest.add(request.body);
    }
    final response = await httpRequest.close();
    final body = await response.fold<List<int>>(
      <int>[],
      (bytes, chunk) => bytes..addAll(chunk),
    );
    final headers = <String, String>{};
    response.headers.forEach((name, values) {
      headers[name.toLowerCase()] = values.join(',');
    });
    return AgoraHttpResponse(
      statusCode: response.statusCode,
      headers: headers,
      body: List<int>.unmodifiable(body),
    );
  }

  @override
  void close({bool force = false}) => _client.close(force: force);
}

/// Exact spec-004 client. Headers and bodies are never logged, and sessions
/// remain in [sessionStore] for the lifetime of this object only.
final class AgoraApiClient implements FrozenSubmissionApiPort {
  AgoraApiClient({
    required Uri baseUrl,
    AgoraHttpTransport? transport,
    AgoraSessionStore? sessionStore,
    DateTime Function()? clock,
  }) : baseUrl = AgoraConfig.explicit(baseUrl.toString()).baseUrl,
       _transport = transport ?? DartHttpTransport(),
       sessionStore = sessionStore ?? AgoraSessionStore(),
       _clock = clock ?? DateTime.now;

  final Uri baseUrl;
  final AgoraSessionStore sessionStore;
  final AgoraHttpTransport _transport;
  final DateTime Function() _clock;
  Future<void>? _sessionCreation;

  @override
  Future<RegionCatalogDto> getRegions() async {
    final response = await _send(
      method: 'GET',
      path: '/v1/regions',
      timeout: AgoraConfig.regionTimeout,
    );
    return _decode(response, RegionCatalogDto.fromJson, expectedStatus: 200);
  }

  @override
  Future<ResolvedRegionDto> resolveRegion(
    double latitude,
    double longitude,
  ) async {
    if (!latitude.isFinite || latitude < -90 || latitude > 90) {
      throw const FormatException('latitude is outside the valid range');
    }
    if (!longitude.isFinite || longitude < -180 || longitude > 180) {
      throw const FormatException('longitude is outside the valid range');
    }
    final response = await _send(
      method: 'POST',
      path: '/v1/regions/resolve',
      body: utf8.encode(
        jsonEncode(<String, Object>{
          'latitude': latitude,
          'longitude': longitude,
        }),
      ),
      timeout: AgoraConfig.regionTimeout,
    );
    return _decode(response, ResolvedRegionDto.fromJson, expectedStatus: 200);
  }

  @override
  Future<AnonymousSessionDto> createAnonymousSession() => createSession();

  /// Creates an anonymous session with an empty, identity-free body and no
  /// identity or authorization header.
  Future<AnonymousSessionDto> createSession() async {
    final response = await _send(
      method: 'POST',
      path: '/v1/sessions',
      timeout: AgoraConfig.regionTimeout,
    );
    final session = _decode(
      response,
      AnonymousSessionDto.fromJson,
      expectedStatus: 201,
    );
    sessionStore.store(session);
    return session;
  }

  @override
  Future<ReceiptDto> submit(
    SubmissionRequestDto request, {
    required String bearerToken,
  }) => _submit(_encodeBody(request.toJson()), bearerToken: bearerToken);

  /// Sends an already-frozen payload so retry bytes cannot drift with editor
  /// state. Refreshes a 401 once, then reuses these identical request bytes.
  @override
  Future<ReceiptDto> submitSnapshot({
    required List<int> requestBytes,
    required String bearerToken,
  }) => _submit(requestBytes, bearerToken: bearerToken);

  @override
  Future<ReceiptDto> getReceipt(String submissionId) async {
    final id = canonicalUuidV4(submissionId, 'submission_id');
    final response = await _send(
      method: 'GET',
      path: '/v1/submissions/$id/receipt',
      timeout: AgoraConfig.regionTimeout,
    );
    final receipt = _decode(response, ReceiptDto.fromJson, expectedStatus: 200);
    _requireReceiptSubmissionId(receipt, id);
    return receipt;
  }

  void close({bool force = false}) => _transport.close(force: force);

  Future<ReceiptDto> _submit(
    List<int> requestBytes, {
    required String bearerToken,
  }) async {
    final frozen = List<int>.unmodifiable(requestBytes);
    final requestedId = _submissionIdFromBytes(frozen);
    var response = await _submissionResponse(frozen, bearerToken);
    final problem = _parseProblem(response);
    if (problem?.status == 401 && problem?.code == 'SESSION_INVALID') {
      sessionStore.clear();
      final session = await _ensureSession();
      response = await _submissionResponse(frozen, session.token);
    }
    final receipt = _decodeAny(
      response,
      ReceiptDto.fromJson,
      expectedStatuses: {200, 201},
    );
    _requireReceiptSubmissionId(receipt, requestedId);
    return receipt;
  }

  static String _submissionIdFromBytes(List<int> requestBytes) {
    final json = _decodeObject(requestBytes);
    return canonicalUuidV4(json['submission_id'], 'submission_id');
  }

  static void _requireReceiptSubmissionId(
    ReceiptDto receipt,
    String requestedId,
  ) {
    if (receipt.submissionId != requestedId) {
      throw const ProtocolException(
        'receipt submission_id does not match request',
      );
    }
  }

  Future<AnonymousSessionDto> _ensureSession() async {
    final active = sessionStore.activeAt(_clock());
    if (active != null) {
      return active;
    }
    final inFlight = _sessionCreation;
    if (inFlight != null) {
      await inFlight;
      final shared = sessionStore.activeAt(_clock());
      if (shared != null) {
        return shared;
      }
    }
    final completion = createSession().then<void>((_) {});
    _sessionCreation = completion;
    try {
      await completion;
      return sessionStore.activeAt(_clock())!;
    } finally {
      if (identical(_sessionCreation, completion)) {
        _sessionCreation = null;
      }
    }
  }

  Future<AgoraHttpResponse> _submissionResponse(
    List<int> requestBytes,
    String token,
  ) => _send(
    method: 'POST',
    path: '/v1/submissions',
    headers: <String, String>{'Authorization': 'Bearer $token'},
    body: requestBytes,
    timeout: AgoraConfig.submissionTimeout,
  );

  Future<AgoraHttpResponse> _send({
    required String method,
    required String path,
    required Duration timeout,
    Map<String, String> headers = const <String, String>{},
    List<int> body = const <int>[],
  }) {
    final allHeaders = <String, String>{
      'Accept': 'application/json',
      'Cache-Control': 'no-store',
      if (body.isNotEmpty) 'Content-Type': 'application/json',
      ...headers,
    };
    return _transport.send(
      AgoraHttpRequest(
        method: method,
        uri: baseUrl.resolve(path),
        headers: Map<String, String>.unmodifiable(allHeaders),
        body: List<int>.unmodifiable(body),
        timeout: timeout,
      ),
    );
  }

  T _decode<T>(
    AgoraHttpResponse response,
    T Function(Map<String, Object?>) parser, {
    required int expectedStatus,
  }) => _decodeAny(response, parser, expectedStatuses: <int>{expectedStatus});

  T _decodeAny<T>(
    AgoraHttpResponse response,
    T Function(Map<String, Object?>) parser, {
    required Set<int> expectedStatuses,
  }) {
    if (!expectedStatuses.contains(response.statusCode)) {
      throw _errorFrom(response);
    }
    _requireJsonContentType(response, 'application/json');
    final json = _decodeObject(response.body);
    return parser(json);
  }

  AgoraApiException _errorFrom(AgoraHttpResponse response) {
    final problem = _parseProblem(response);
    return AgoraApiException(
      statusCode: response.statusCode,
      problem: problem,
      retryAfter: _parseRetryAfter(
        response.headers['retry-after'],
        now: _clock(),
      ),
    );
  }

  ProblemDto? _parseProblem(AgoraHttpResponse response) {
    try {
      _requireJsonContentType(response, 'application/problem+json');
      final problem = ProblemDto.fromJson(_decodeObject(response.body));
      return problem.status == response.statusCode ? problem : null;
    } on Object {
      // Malformed failures are mapped without exposing any response fragment.
      return null;
    }
  }

  static void _requireJsonContentType(
    AgoraHttpResponse response,
    String expected,
  ) {
    final value = response.headers['content-type']
        ?.split(';')
        .first
        .trim()
        .toLowerCase();
    if (value != expected) {
      throw const FormatException('response content type is invalid');
    }
  }

  static Map<String, Object?> _decodeObject(List<int> body) {
    final value = jsonDecode(utf8.decode(body));
    if (value is! Map<String, Object?>) {
      throw const FormatException('response JSON must be an object');
    }
    return value;
  }

  static List<int> _encodeBody(Map<String, Object> value) =>
      List<int>.unmodifiable(utf8.encode(jsonEncode(value)));

  static Duration? _parseRetryAfter(String? value, {required DateTime now}) {
    if (value == null) {
      return null;
    }
    final seconds = int.tryParse(value.trim());
    if (seconds != null && seconds >= 0) {
      return Duration(seconds: seconds);
    }
    try {
      final instant = HttpDate.parse(value);
      final until = instant.toUtc().difference(now.toUtc());
      return until.isNegative ? Duration.zero : until;
    } on FormatException {
      return null;
    }
  }
}

/// A syntactically valid response that violates the endpoint's identity
/// contract. The client never exposes response bodies through this exception.
final class ProtocolException implements Exception {
  const ProtocolException(this.message);

  final String message;

  @override
  String toString() => 'ProtocolException: $message';
}

/// Safe mapped failure. It never includes the request, response bytes, bearer
/// token, coordinates, or reflection text.
final class AgoraApiException implements Exception {
  const AgoraApiException({
    required this.statusCode,
    this.problem,
    this.retryAfter,
  });

  final int statusCode;
  final ProblemDto? problem;
  final Duration? retryAfter;

  String? get code => problem?.code;

  @override
  String toString() => 'AgoraApiException($statusCode, ${code ?? 'UNKNOWN'})';
}
