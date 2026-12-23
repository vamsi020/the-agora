import 'dart:convert';

import 'package:agora_mobile/api/agora_api_client.dart';
import 'package:agora_mobile/api/contracts.dart';
import 'package:agora_mobile/config/agora_config.dart';
import 'package:agora_mobile/core/submission_snapshot.dart';
import 'package:flutter_test/flutter_test.dart';

import 'fixtures.dart';

void main() {
  group('AgoraApiClient', () {
    test('maps exact endpoint shapes and unauthenticated receipt', () async {
      final transport = FakeTransport((request) {
        switch (request.uri.path) {
          case '/v1/regions':
            return jsonResponse(200, fixture('regions'));
          case '/v1/regions/resolve':
            expect(request.headers['Authorization'], isNull);
            expect(jsonDecode(utf8.decode(request.body)), {
              'latitude': 40.1,
              'longitude': -74.1,
            });
            return jsonResponse(200, fixture('resolved_region'));
          case '/v1/submissions/00000000-0000-4000-8000-000000000001/receipt':
            expect(request.headers['Authorization'], isNull);
            return jsonResponse(200, fixture('receipt'));
          default:
            fail('unexpected request ${request.method} ${request.uri.path}');
        }
      });
      final client = testClient(transport);

      expect((await client.getRegions()).catalogVersion, 1);
      expect((await client.resolveRegion(40.1, -74.1)).regionCode, 'CA');
      expect(
        (await client.getReceipt(receiptId)).status,
        ReceiptStatus.accepted,
      );
      expect(
        transport.requests.every(
          (r) => r.headers['Cache-Control'] == 'no-store',
        ),
        isTrue,
      );
      expect(
        transport.requests.map((r) => r.timeout),
        everyElement(AgoraConfig.regionTimeout),
      );
    });

    test('session creation is anonymous, bodyless, and memory only', () async {
      final transport = FakeTransport((request) {
        expect(request.method, 'POST');
        expect(request.uri.path, '/v1/sessions');
        expect(request.body, isEmpty);
        expect(request.headers['Authorization'], isNull);
        expect(
          request.headers.keys,
          isNot(contains(startsWith('X-Agora-Install'))),
        );
        return jsonResponse(201, fixture('session'));
      });
      final client = testClient(transport);

      final session = await client.createSession();
      expect(
        client.sessionStore.tokenAt(DateTime.utc(2029, 12, 31)),
        session.token,
      );
      client.sessionStore.clear();
      expect(client.sessionStore.activeAt(DateTime.utc(2029, 12, 31)), isNull);
    });

    test('submit uses bearer and 15-second timeout', () async {
      final snapshot = submission();
      final transport = FakeTransport((request) {
        if (request.uri.path == '/v1/sessions') {
          return jsonResponse(201, fixture('session'));
        }
        expect(request.uri.path, '/v1/submissions');
        expect(
          request.headers['Authorization'],
          'Bearer synthetic-anonymous-token',
        );
        expect(request.timeout, AgoraConfig.submissionTimeout);
        expect(request.body, snapshot.requestBytes);
        return jsonResponse(201, fixture('receipt'));
      });
      final client = testClient(transport);
      await client.createSession();
      await client.submitSnapshot(
        requestBytes: snapshot.requestBytes,
        bearerToken: 'synthetic-anonymous-token',
      );
      expect(transport.requests, hasLength(2));
    });

    test('receipt lookup rejects a mismatched submission_id', () async {
      final mismatched = <String, Object?>{
        ...fixture('receipt'),
        'submission_id': '00000000-0000-4000-8000-000000000002',
      };
      final client = testClient(
        FakeTransport((_) => jsonResponse(200, mismatched)),
      );

      await expectLater(
        client.getReceipt(receiptId),
        throwsA(isA<ProtocolException>()),
      );
    });

    test('submit rejects a mismatched receipt submission_id', () async {
      final mismatched = <String, Object?>{
        ...fixture('receipt'),
        'submission_id': '00000000-0000-4000-8000-000000000002',
      };
      final client = testClient(
        FakeTransport((_) => jsonResponse(201, mismatched)),
      );

      await expectLater(
        client.submitSnapshot(
          requestBytes: submission().requestBytes,
          bearerToken: 'synthetic-anonymous-token',
        ),
        throwsA(isA<ProtocolException>()),
      );
    });

    test(
      'one 401 refresh retries identical normalized submission bytes',
      () async {
        final snapshot = submission();
        var sessions = 0;
        var submissions = 0;
        final transport = FakeTransport((request) {
          if (request.uri.path == '/v1/sessions') {
            sessions++;
            return jsonResponse(201, {
              ...fixture('session'),
              'token': 'token-$sessions',
            });
          }
          submissions++;
          expect(request.body, snapshot.requestBytes);
          expect(
            request.headers['Authorization'],
            'Bearer ${submissions == 1 ? 'expired-token' : 'token-1'}',
          );
          return submissions == 1
              ? jsonResponse(401, problem(code: 'SESSION_INVALID'))
              : jsonResponse(201, fixture('receipt'));
        });

        await testClient(transport).submitSnapshot(
          requestBytes: snapshot.requestBytes,
          bearerToken: 'expired-token',
        );
        expect(sessions, 1);
        expect(submissions, 2);
      },
    );

    test('malformed or inexact 401 problems never refresh', () async {
      final valid = problem(code: 'SESSION_INVALID');
      final cases = <String, AgoraHttpResponse>{
        'malformed body': AgoraHttpResponse(
          statusCode: 401,
          headers: const {'content-type': 'application/problem+json'},
          body: utf8.encode('{"code":"SESSION_INVALID"'),
        ),
        'wrong content type': AgoraHttpResponse(
          statusCode: 401,
          headers: const {'content-type': 'application/json'},
          body: utf8.encode(jsonEncode(valid)),
        ),
        'wrong status in body': jsonResponse(401, {...valid, 'status': 400}),
        'unknown body field': jsonResponse(401, {...valid, 'unexpected': true}),
        'wrong code': jsonResponse(401, {...valid, 'code': 'VALIDATION_ERROR'}),
      };

      for (final entry in cases.entries) {
        var sessions = 0;
        var submissions = 0;
        final transport = FakeTransport((request) {
          if (request.uri.path == '/v1/sessions') {
            sessions++;
          }
          submissions++;
          return entry.value;
        });
        await expectLater(
          testClient(transport).submitSnapshot(
            requestBytes: submission().requestBytes,
            bearerToken: 'expired-token',
          ),
          throwsA(
            entry.key == 'wrong code'
                ? isA<AgoraApiException>().having(
                    (error) => error.code,
                    'code',
                    'VALIDATION_ERROR',
                  )
                : isA<AgoraApiException>().having(
                    (error) => error.problem,
                    'problem',
                    isNull,
                  ),
          ),
          reason: entry.key,
        );
        expect(sessions, 0, reason: entry.key);
        expect(submissions, 1, reason: entry.key);
      }
    });

    test('401 accepts charset and refreshes once', () async {
      var sessions = 0;
      var submissions = 0;
      final transport = FakeTransport((request) {
        if (request.uri.path == '/v1/sessions') {
          sessions++;
          return jsonResponse(201, fixture('session'));
        }
        submissions++;
        return submissions == 1
            ? jsonResponse(
                401,
                problem(code: 'SESSION_INVALID'),
                headers: const {
                  'content-type': 'application/problem+json; charset=utf-8',
                },
              )
            : jsonResponse(201, fixture('receipt'));
      });

      await testClient(transport).submitSnapshot(
        requestBytes: submission().requestBytes,
        bearerToken: 'expired-token',
      );
      expect(sessions, 1);
      expect(submissions, 2);
    });

    test('401 refresh happens once and second problem is returned', () async {
      var sessions = 0;
      var submissions = 0;
      final transport = FakeTransport((request) {
        if (request.uri.path == '/v1/sessions') {
          sessions++;
          return jsonResponse(201, fixture('session'));
        }
        submissions++;
        return jsonResponse(401, problem(code: 'SESSION_INVALID'));
      });

      await expectLater(
        testClient(transport).submitSnapshot(
          requestBytes: submission().requestBytes,
          bearerToken: 'synthetic-anonymous-token',
        ),
        throwsA(
          isA<AgoraApiException>().having(
            (e) => e.code,
            'code',
            'SESSION_INVALID',
          ),
        ),
      );
      expect(sessions, 1);
      expect(submissions, 2);
    });

    test('problem mapping preserves safe code and Retry-After', () async {
      final transport = FakeTransport(
        (_) => jsonResponse(
          429,
          problem(code: 'WEEKLY_LIMIT'),
          headers: {'retry-after': '37'},
        ),
      );
      await expectLater(
        testClient(transport).getRegions(),
        throwsA(
          isA<AgoraApiException>()
              .having((e) => e.statusCode, 'status', 429)
              .having((e) => e.code, 'code', 'WEEKLY_LIMIT')
              .having(
                (e) => e.retryAfter,
                'retry',
                const Duration(seconds: 37),
              ),
        ),
      );
    });

    test(
      'malformed DTO, problem, and response failures do not echo bytes',
      () async {
        final token = 'sensitive-response-canary';
        final client = testClient(
          FakeTransport(
            (_) => AgoraHttpResponse(
              statusCode: 503,
              headers: const {},
              body: utf8.encode(token),
            ),
          ),
        );
        try {
          await client.getRegions();
          fail('expected failure');
        } on AgoraApiException catch (error) {
          expect(error.problem, isNull);
          expect(error.toString(), isNot(contains(token)));
        }
      },
    );

    test('strict request validation rejects invalid coordinates', () async {
      final transport = FakeTransport(
        (_) => jsonResponse(200, fixture('resolved_region')),
      );
      final client = testClient(transport);
      await expectLater(client.resolveRegion(91, 0), throwsFormatException);
      await expectLater(
        client.resolveRegion(0, double.nan),
        throwsFormatException,
      );
      expect(transport.requests, isEmpty);
    });
  });
}

const receiptId = '00000000-0000-4000-8000-000000000001';

AgoraApiClient testClient(FakeTransport transport) => AgoraApiClient(
  baseUrl: Uri.parse('https://api.example.test'),
  transport: transport,
  clock: () => DateTime.utc(2029, 12, 31, 12),
);

NormalizedSubmissionSnapshot submission() => NormalizedSubmissionSnapshot(
  submissionId: receiptId,
  normalizedText: syntheticReflection(),
  regionCode: 'CA',
  regionCatalogVersion: 1,
);

Map<String, Object?> problem({required String code}) {
  final status = code == 'SESSION_INVALID' ? 401 : 429;
  return {...fixture('problem'), 'code': code, 'status': status};
}

AgoraHttpResponse jsonResponse(
  int status,
  Object body, {
  Map<String, String> headers = const {},
}) => AgoraHttpResponse(
  statusCode: status,
  headers: {
    'content-type': status >= 400
        ? 'application/problem+json'
        : 'application/json',
    ...headers,
  },
  body: utf8.encode(jsonEncode(body)),
);

final class FakeTransport implements AgoraHttpTransport {
  FakeTransport(this.handler);

  final AgoraHttpResponse Function(AgoraHttpRequest) handler;
  final List<AgoraHttpRequest> requests = <AgoraHttpRequest>[];

  @override
  Future<AgoraHttpResponse> send(AgoraHttpRequest request) async {
    requests.add(request);
    return handler(request);
  }

  @override
  void close({bool force = false}) {}
}
