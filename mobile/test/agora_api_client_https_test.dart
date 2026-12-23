import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:agora_mobile/api/agora_api_client.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  late Directory fixtureDirectory;
  late File certificate;
  late File privateKey;
  late File ca;

  setUpAll(() async {
    fixtureDirectory = await Directory.systemTemp.createTemp('agora-https-');
    certificate = File('${fixtureDirectory.path}/server.pem');
    privateKey = File('${fixtureDirectory.path}/server-key.pem');
    ca = File('${fixtureDirectory.path}/ca.pem');
    await Process.run('openssl', [
      'req',
      '-x509',
      '-newkey',
      'rsa:2048',
      '-nodes',
      '-keyout',
      '${fixtureDirectory.path}/ca-key.pem',
      '-out',
      ca.path,
      '-days',
      '1',
      '-subj',
      '/CN=Agora test CA',
    ]);
    await Process.run('openssl', [
      'req',
      '-newkey',
      'rsa:2048',
      '-nodes',
      '-keyout',
      privateKey.path,
      '-out',
      '${fixtureDirectory.path}/server.csr',
      '-subj',
      '/CN=127.0.0.1',
      '-addext',
      'subjectAltName=IP:127.0.0.1',
    ]);
    await Process.run('openssl', [
      'x509',
      '-req',
      '-in',
      '${fixtureDirectory.path}/server.csr',
      '-CA',
      ca.path,
      '-CAkey',
      '${fixtureDirectory.path}/ca-key.pem',
      '-CAcreateserial',
      '-out',
      certificate.path,
      '-days',
      '1',
      '-copy_extensions',
      'copyall',
    ]);
  });

  tearDownAll(() async {
    await fixtureDirectory.delete(recursive: true);
  });

  test('Dart transport rejects a CA outside platform trust', () async {
    final fixture = await startFixture(certificate, privateKey);
    addTearDown(fixture.close);
    final client = AgoraApiClient(
      baseUrl: Uri.parse('https://127.0.0.1:${fixture.port}'),
    );
    addTearDown(() => client.close(force: true));

    await expectLater(client.getRegions(), throwsA(isA<HandshakeException>()));
  });

  test('Dart transport succeeds with an explicitly trusted debug CA', () async {
    final fixture = await startFixture(certificate, privateKey);
    addTearDown(fixture.close);
    final context = SecurityContext(withTrustedRoots: false)
      ..setTrustedCertificates(ca.path);
    final client = AgoraApiClient(
      baseUrl: Uri.parse('https://127.0.0.1:${fixture.port}'),
      transport: DartHttpTransport(client: HttpClient(context: context)),
    );
    addTearDown(() => client.close(force: true));

    expect((await client.getRegions()).regions.single.code, 'CA');
  });
}

Future<HttpsFixture> startFixture(File certificate, File privateKey) async {
  final context = SecurityContext()
    ..useCertificateChain(certificate.path)
    ..usePrivateKey(privateKey.path);
  final server = await HttpServer.bindSecure(
    InternetAddress.loopbackIPv4,
    0,
    context,
  );
  final serving = server.listen((request) async {
    request.response
      ..statusCode = HttpStatus.ok
      ..headers.contentType = ContentType.json
      ..write(
        jsonEncode({
          'catalog_version': 1,
          'regions': [
            {'code': 'CA', 'name': 'Canada'},
          ],
        }),
      );
    await request.response.close();
  });
  return HttpsFixture(server, serving);
}

final class HttpsFixture {
  const HttpsFixture(this.server, this.subscription);

  final HttpServer server;
  final StreamSubscription<dynamic> subscription;
  int get port => server.port;

  Future<void> close() async {
    await server.close(force: true);
    await subscription.cancel();
  }
}
