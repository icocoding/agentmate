import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:agentmate_sessions/agentmate_sessions.dart';
export 'package:agentmate_sessions/agentmate_sessions.dart' show SessionFailure;

export 'src/platform.dart';
export 'src/message_asset.dart';

final _secretText = RegExp(r'^[A-Za-z0-9_-]{43}$');
final _proxyID = RegExp(r'^[0-9a-f]{64}$');
Uri lanOrigin(String raw) {
  final origin = Uri.tryParse(raw);
  if (origin == null ||
      origin.scheme != 'https' ||
      origin.port <= 0 ||
      origin.port > 65535 ||
      origin.userInfo.isNotEmpty ||
      origin.hasQuery ||
      origin.hasFragment ||
      (origin.path.isNotEmpty && origin.path != '/')) {
    throw const SessionFailure('PAIRING_INVALID');
  }
  final address = InternetAddress.tryParse(origin.host);
  if (address == null ||
      address.type != InternetAddressType.IPv4 ||
      address.address != origin.host) {
    throw const SessionFailure('PAIRING_INVALID');
  }
  final octets = address.rawAddress;
  if (octets[0] == 0 ||
      octets[0] >= 224 ||
      (octets[0] == 169 && octets[1] == 254)) {
    throw const SessionFailure('PAIRING_INVALID');
  }
  return Uri.parse(origin.origin);
}

class LANInvitation {
  const LANInvitation(this.origin, this.certificate, this.ticket);

  factory LANInvitation.parse(String input) {
    final uri = input.length <= 2048 ? Uri.tryParse(input) : null;
    if (uri == null ||
        uri.scheme != 'agma-lan' ||
        uri.authority != 'v1' ||
        uri.path.isNotEmpty ||
        uri.hasFragment) {
      throw const SessionFailure('PAIRING_INVALID');
    }
    final fields = uri.queryParametersAll;
    final origin = fields['origin']?.singleOrNull;
    final certificate = fields['cert']?.singleOrNull;
    final ticket = fields['ticket']?.singleOrNull;
    if (fields.length != 3 ||
        origin == null ||
        certificate == null ||
        !RegExp(r'^[A-Za-z0-9_-]{160,1400}$').hasMatch(certificate) ||
        ticket == null ||
        !_secretText.hasMatch(ticket)) {
      throw const SessionFailure('PAIRING_INVALID');
    }
    return LANInvitation(lanOrigin(origin), certificate, ticket);
  }

  final Uri origin;
  final String certificate;
  final String ticket;
}

class LanDevice {
  const LanDevice(
    this.origin,
    this.certificate,
    this.token,
    this.proxyID,
    this.label, {
    this.remark = '',
  });

  factory LanDevice.restore(Json json) => LanDevice(
    lanOrigin(field(json, 'origin')),
    field(json, 'certificate'),
    field(json, 'token'),
    field(json, 'proxy_id'),
    field(json, 'label'),
    remark: optionalField(json, 'remark') ?? '',
  );

  final Uri origin;
  final String certificate;
  final String token;
  final String proxyID;
  final String label;
  final String remark;

  Json toJson() => {
    'origin': origin.toString(),
    'certificate': certificate,
    'token': token,
    'proxy_id': proxyID,
    'label': label,
    if (remark.isNotEmpty) 'remark': remark,
  };
}

class LanClient {
  const LanClient();

  Future<LanDevice> pair(
    LANInvitation invitation,
    void Function(String) verification,
  ) async {
    final random = Random.secure();
    final token = base64Url
        .encode(List.generate(32, (_) => random.nextInt(256)))
        .replaceAll('=', '');
    final pending = await _call(
      invitation.origin,
      invitation.certificate,
      token,
      'POST',
      '/agma/lan/v1/pair',
      {
        'ticket': invitation.ticket,
        'label': Platform.isIOS ? 'iPhone' : 'Android',
      },
    );
    final code = field(pending, 'verification');
    if (pending['status'] != 'pending' || !RegExp(r'^\d{6}$').hasMatch(code)) {
      throw const SessionFailure('BAD_RESPONSE');
    }
    verification(code);
    final clock = Stopwatch()..start();
    while (clock.elapsed < const Duration(seconds: 90)) {
      final data = await _call(
        invitation.origin,
        invitation.certificate,
        token,
        'GET',
        '/agma/lan/v1/device',
      );
      if (data['status'] == 'approved') {
        final id = field(data, 'proxy_id');
        if (!_proxyID.hasMatch(id)) throw const SessionFailure('BAD_RESPONSE');
        return LanDevice(
          invitation.origin,
          invitation.certificate,
          token,
          id,
          field(data, 'label'),
          remark: optionalField(data, 'remark') ?? '',
        );
      }
      if (data['status'] != 'pending')
        throw const SessionFailure('BAD_RESPONSE');
      await Future<void>.delayed(const Duration(seconds: 1));
    }
    throw const SessionFailure('PAIRING_INVALID');
  }

  Future<int> version(LanDevice device) async =>
      (await hostInfo(device)).version;

  Future<({int version, String label, String remark})> hostInfo(
    LanDevice device,
  ) => _hostInfo(device, const Duration(seconds: 22));

  Future<({int version, String label, String remark})> probe(
    LanDevice device,
  ) => _hostInfo(device, const Duration(milliseconds: 1500));

  Future<({int version, String label, String remark})> _hostInfo(
    LanDevice device,
    Duration timeout,
  ) async {
    final data =
        await _call(
          device.origin,
          device.certificate,
          device.token,
          'GET',
          '/agma/lan/v1/device',
          null,
          timeout,
        ).timeout(
          timeout,
          onTimeout: () => throw const SessionFailure('NETWORK_ERROR'),
        );
    if (data['status'] != 'approved' || data['proxy_id'] != device.proxyID) {
      throw const SessionFailure('PAIRING_INVALID');
    }
    return (
      version: data['request_version'] == 2 ? 2 : 1,
      label: optionalField(data, 'label') ?? device.label,
      remark: optionalField(data, 'remark') ?? '',
    );
  }

  Future<Json> request(
    LanDevice device,
    int version,
    String method,
    Json parameters, {
    String? requestID,
  }) async {
    final data = await _call(
      device.origin,
      device.certificate,
      device.token,
      'POST',
      '/agma/lan/v$version/request',
      {
        'method': method,
        'params': parameters,
        if (requestID != null) 'request_id': requestID,
      },
    );
    if (data['ok'] != true) {
      throw SessionFailure(
        field(object(data['error']), 'code'),
        fromHost: true,
      );
    }
    return object(data['result']);
  }

  Future<Json> _call(
    Uri origin,
    String certificate,
    String token,
    String verb,
    String path, [
    Json? body,
    Duration timeout = const Duration(seconds: 22),
  ]) async {
    final HttpClient client;
    try {
      final trust = SecurityContext(withTrustedRoots: false);
      final der = base64Url.decode(base64Url.normalize(certificate));
      // The Dart VM trust store imports this certificate in PEM form.
      // The invitation continues to carry the compact DER representation.
      final lines = RegExp(r'.{1,64}')
          .allMatches(base64Encode(der))
          .map((m) => m.group(0))
          .join('\n');
      trust.setTrustedCertificatesBytes(
        ascii.encode(
          '-----BEGIN CERTIFICATE-----\n$lines\n-----END CERTIFICATE-----\n',
        ),
      );
      client = HttpClient(context: trust)
        ..connectionTimeout = const Duration(milliseconds: 1500)
        ..findProxy = (_) => 'DIRECT';
    } on TlsException {
      throw const SessionFailure('PAIRING_INVALID');
    } on FormatException {
      throw const SessionFailure('PAIRING_INVALID');
    }
    try {
      final request = await client
          .openUrl(verb, origin.resolve(path))
          .timeout(timeout);
      request.followRedirects = false;
      request.headers.set(HttpHeaders.authorizationHeader, 'Bearer $token');
      request.headers.set(HttpHeaders.acceptHeader, 'application/json');
      if (body != null) {
        request.headers.contentType = ContentType.json;
        request.write(jsonEncode(body));
      }
      final response = await request.close().timeout(timeout);
      final bytes = <int>[];
      await for (final chunk in response.timeout(timeout)) {
        if (bytes.length + chunk.length > 2 * 1024 * 1024)
          throw const SessionFailure('BAD_RESPONSE');
        bytes.addAll(chunk);
      }
      if (response.statusCode == HttpStatus.unauthorized)
        throw const SessionFailure('UNAUTHORIZED');
      if (response.statusCode == HttpStatus.notFound)
        throw const SessionFailure('REQUEST_NOT_FOUND');
      final output = object(jsonDecode(utf8.decode(bytes)));
      if (response.statusCode >= 300)
        throw SessionFailure(field(object(output['error']), 'code'));
      return output;
    } on HandshakeException {
      throw const SessionFailure('PAIRING_INVALID');
    } on IOException {
      throw const SessionFailure('NETWORK_ERROR');
    } on TimeoutException {
      throw const SessionFailure('NETWORK_ERROR');
    } on FormatException {
      throw const SessionFailure('BAD_RESPONSE');
    } finally {
      client.close(force: true);
    }
  }
}

class LanTransport implements SessionTransport {
  const LanTransport(this.client, this.device, this.version);
  final LanClient client;
  final LanDevice device;
  final int version;

  @override
  Future<Json> invoke(String method, Json parameters, {String? requestID}) =>
      client.request(device, version, method, parameters, requestID: requestID);
}
