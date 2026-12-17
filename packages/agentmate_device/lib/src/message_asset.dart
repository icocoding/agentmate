import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import 'package:agentmate_sessions/agentmate_sessions.dart';

Future<Uint8List> downloadMessageAsset(Uri uri, {required bool image}) async {
  final error = SessionFailure(
    image ? 'IMAGE_UNAVAILABLE' : 'FILE_UNAVAILABLE',
  );
  if (uri.scheme != 'https' || uri.host.isEmpty || uri.userInfo.isNotEmpty) {
    throw error;
  }
  const timeout = Duration(seconds: 8);
  final limit = image ? 4 * 1024 * 1024 : DraftAttachment.sizeLimit;
  final client = HttpClient()..connectionTimeout = timeout;
  try {
    final request = await client.getUrl(uri).timeout(timeout);
    request.followRedirects = false;
    if (image) request.headers.set(HttpHeaders.acceptHeader, 'image/*');
    final response = await request.close().timeout(timeout);
    if (response.statusCode != HttpStatus.ok ||
        response.contentLength > limit ||
        (image && response.headers.contentType?.primaryType != 'image')) {
      throw error;
    }
    final data = BytesBuilder(copy: false);
    final watch = Stopwatch()..start();
    await for (final chunk in response.timeout(timeout)) {
      if (data.length + chunk.length > limit || watch.elapsed > timeout) {
        throw error;
      }
      data.add(chunk);
    }
    return data.takeBytes();
  } on IOException {
    throw error;
  } on TimeoutException {
    throw error;
  } finally {
    client.close(force: true);
  }
}
