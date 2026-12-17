import 'package:agentmate_sessions/agentmate_sessions.dart';
import 'package:flutter_test/flutter_test.dart';

class FixtureTransport implements SessionTransport {
  final calls = <(String, Json, String?)>[];
  String? missing;
  bool fromHost = true;
  late TextReceipt reply;

  @override
  Future<Json> invoke(
    String method,
    Json parameters, {
    String? requestID,
  }) async {
    calls.add((method, parameters, requestID));
    if (method == 'requests.status' && missing != null) {
      throw SessionFailure(missing!, fromHost: fromHost);
    }
    return {
      'request_id': reply.id,
      'state': reply.state,
      'thread_id': ?reply.threadID,
    };
  }
}

void main() {
  test('restored outbox repeats the original send only after an owned lookup returns missing', () async {
    final first = PendingText.begin(
      'a',
      'native-id',
      'fixture text',
      model: 'gpt-test',
      reasoning: 'high',
      attachments: ['uploaded-fixture'],
    );
    final restored = PendingText.restore(first.toJson());
    final transport = FixtureTransport()
      ..missing = 'REQUEST_NOT_FOUND'
      ..reply = TextReceipt(first.id, 'queued', 'native-id', null);
    expect((await restored.deliver(transport, recover: true)).accepted, isTrue);
    expect(transport.calls.map((call) => call.$1), [
      'requests.status',
      'messages.send',
    ]);
    expect(transport.calls.first.$2, {'request_id': first.id});
    expect(transport.calls.first.$3, isNull);
    expect(transport.calls.last.$2, {
      'project_id': 'a',
      'thread_id': 'native-id',
      'text': 'fixture text',
      'model': 'gpt-test',
      'reasoning_effort': 'high',
      'attachments': ['uploaded-fixture'],
    });
    expect(transport.calls.last.$3, first.id);
  });

  test(
    'a transport-level 404 does not cause another native submission',
    () async {
      final action = PendingText.begin('a', null, 'fixture text');
      final transport = FixtureTransport()
        ..missing = 'REQUEST_NOT_FOUND'
        ..fromHost = false;
      await expectLater(
        action.deliver(transport, recover: true),
        throwsA(isA<SessionFailure>()),
      );
      expect(transport.calls.single.$1, 'requests.status');
    },
  );

  test('uncertain and partial receipts never cause a second create', () async {
    final action = PendingText.begin('a', null, 'first message');
    final transport = FixtureTransport()
      ..reply = TextReceipt(action.id, 'uncertain', null, null);
    expect((await action.deliver(transport, recover: true)).state, 'uncertain');
    transport.reply = TextReceipt(action.id, 'created', 'native-new', null);
    final receipt = await action.deliver(transport, recover: true);
    expect(receipt.threadID, 'native-new');
    expect(receipt.accepted, isFalse);
    expect(
      transport.calls.map((call) => call.$1),
      everyElement('requests.status'),
    );
  });
}
