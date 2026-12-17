import 'dart:convert';
import 'dart:math';
import 'dart:typed_data';

part 'src/message_presentation.dart';
part 'src/timeline.dart';

typedef Json = Map<String, dynamic>;

const maxMessageTextBytes = 24000;

bool isMessageTextValid(String text) =>
    utf8.encode(text).length <= maxMessageTextBytes;

String messageTooLongText({required bool chinese}) => chinese
    ? '每条消息最多 24,000 个 UTF-8 字节，请缩短后再发送。'
    : 'Messages can contain up to 24,000 UTF-8 bytes. Shorten the message and try again.';

Uint8List? decodeImagePreview(Json response) {
  final data = response['data'];
  if (data is! String || data.length > 94 * 1024) return null;
  try {
    final bytes = base64Decode(data);
    if (bytes.isNotEmpty && bytes.length <= 68 * 1024) return bytes;
  } on FormatException {
    return null;
  }
  return null;
}

abstract interface class DisplayableFailure implements Exception {
  String get description;
}

abstract interface class CodedFailure implements DisplayableFailure {
  String get code;
}

class SessionFailure implements CodedFailure {
  const SessionFailure(this.code, {this.fromHost = false});

  @override
  final String code;
  final bool fromHost;

  @override
  String get description => code;

  @override
  String toString() => code;
}

Json object(Object? value) {
  if (value is! Json) throw const SessionFailure('BAD_RESPONSE');
  return value;
}

String field(Json json, String name) {
  final value = json[name];
  if (value is! String || value.isEmpty) {
    throw const SessionFailure('BAD_RESPONSE');
  }
  return value;
}

String? optionalField(Json json, String name) {
  final value = json[name];
  if (value == null || value == '') return null;
  return field(json, name);
}

List<T> rows<T>(Json json, String key, T Function(Json) parse) {
  final list = json[key];
  if (list is! List) throw const SessionFailure('BAD_RESPONSE');
  return list.map((value) => parse(object(value))).toList();
}

abstract interface class SessionTransport {
  Future<Json> invoke(String method, Json parameters, {String? requestID});
}

final _random = Random.secure();
final _requestPattern = RegExp(r'^[0-9a-f]{32}$');

String newRequestID() => List.generate(
  16,
  (_) => _random.nextInt(256).toRadixString(16).padLeft(2, '0'),
).join();

class TextReceipt {
  const TextReceipt(this.id, this.state, this.threadID, this.errorCode);

  factory TextReceipt.parse(Json json, String expected) {
    final id = field(json, 'request_id');
    final state = field(json, 'state');
    final thread = json['thread_id'] as String?;
    if (id != expected ||
        !const {
          'created',
          'submitted',
          'queued',
          'steered',
          'has_reply',
          'uncertain',
          'failed',
          'withdrawn',
          'interrupted',
        }.contains(state) ||
        (state == 'created' && (thread == null || thread.isEmpty))) {
      throw const SessionFailure('BAD_RESPONSE');
    }
    return TextReceipt(
      id,
      state,
      thread,
      json['error'] == null ? null : field(object(json['error']), 'code'),
    );
  }

  final String id;
  final String state;
  final String? threadID;
  final String? errorCode;

  bool get accepted => const {
    'queued',
    'submitted',
    'steered',
    'has_reply',
    'interrupted',
  }.contains(state);
}

class PendingText {
  PendingText(
    this.id,
    this.project,
    this.thread,
    this.text, {
    this.model,
    this.reasoning,
    this.permission,
    this.steerTurn,
    this.attachments = const [],
  });

  factory PendingText.begin(
    String project,
    String? thread,
    String text, {
    String? model,
    String? reasoning,
    String? permission,
    String? steerTurn,
    List<String> attachments = const [],
  }) => PendingText(
    newRequestID(),
    project,
    thread,
    text,
    model: model,
    reasoning: reasoning,
    permission: permission,
    steerTurn: steerTurn,
    attachments: List.unmodifiable(attachments),
  );

  factory PendingText.restore(Json json) {
    final id = field(json, 'id');
    if (!_requestPattern.hasMatch(id))
      throw const SessionFailure('BAD_RESPONSE');
    return PendingText(
      id,
      field(json, 'project'),
      json['thread'] as String?,
      json['text'] as String,
      model: optionalField(json, 'model'),
      reasoning: optionalField(json, 'reasoning_effort'),
      permission: optionalField(json, 'permission_mode'),
      steerTurn: optionalField(json, 'turn_id'),
      attachments: List<String>.unmodifiable(
        json['attachments'] as List? ?? const [],
      ),
    );
  }

  final String id;
  final String project;
  final String? thread;
  final String text;
  final String? model;
  final String? reasoning, permission, steerTurn;
  final List<String> attachments;
  bool get createsThread => thread == null;

  Json toJson() => {
    'id': id,
    'project': project,
    'thread': thread,
    'text': text,
    if (model != null) 'model': model,
    if (reasoning != null) 'reasoning_effort': reasoning,
    if (permission != null) 'permission_mode': permission,
    if (steerTurn != null) 'turn_id': steerTurn,
    if (attachments.isNotEmpty) 'attachments': attachments,
  };

  Future<TextReceipt> deliver(
    SessionTransport transport, {
    required bool recover,
  }) async {
    if (recover) {
      try {
        final receipt = await transport.invoke('requests.status', {
          'request_id': id,
        });
        return TextReceipt.parse(receipt, id);
      } on SessionFailure catch (error) {
        if (error.code != 'REQUEST_NOT_FOUND' || !error.fromHost) rethrow;
      }
    }
    final receipt = await transport.invoke(
      createsThread
          ? 'threads.create'
          : steerTurn != null
          ? 'messages.steer'
          : 'messages.send',
      {
        'project_id': project,
        if (thread != null) 'thread_id': thread,
        'text': text,
        if (model != null) 'model': model,
        if (reasoning != null) 'reasoning_effort': reasoning,
        if (permission != null) 'permission_mode': permission,
        if (const {
          'full',
          'custom',
          'full-access',
          'danger-full-access',
          'unrestricted',
        }.contains(permission))
          'permission_confirmed': true,
        if (steerTurn != null) 'turn_id': steerTurn,
        if (attachments.isNotEmpty) 'attachments': attachments,
      },
      requestID: id,
    );
    return TextReceipt.parse(receipt, id);
  }
}

class SessionProject {
  const SessionProject(
    this.id,
    this.title,
    this.canCreate, {
    this.section = '',
    this.host = 'codex',
    this.sourceID,
  });
  factory SessionProject.parse(Json json) => SessionProject(
    field(json, 'id'),
    field(json, 'label'),
    json['can_create'] == true,
    sourceID: optionalField(json, 'source_id'),
    section: json['section'] as String? ?? '',
    host: optionalField(json, 'host') == 'dsh' ? 'dsh' : 'codex',
  );
  final String id;
  final String title;
  final bool canCreate;
  final String section;
  final String? sourceID;
  final String host;
  bool get isDsh => host == 'dsh';
  String get hostName => isDsh ? 'DeepSeek Harness' : 'Codex';
}

class SessionThread {
  const SessionThread(
    this.id,
    this.title,
    this.canSend, {
    this.updatedAt,
    this.unread = false,
    this.status = 'unavailable',
    this.model,
    this.reasoning,
    this.nativeID,
  });
  factory SessionThread.parse(Json json) => SessionThread(
    field(json, 'id'),
    field(json, 'title'),
    json['can_send'] == true,
    updatedAt: DateTime.tryParse(json['updated_at'] as String? ?? ''),
    unread: json['unread'] == true,
    status: json['run_status'] as String? ?? 'unavailable',
    model: optionalField(json, 'model'),
    reasoning: optionalField(json, 'reasoning_effort'),
    nativeID: optionalField(json, 'native_id'),
  );
  final String id;
  final String title;
  final bool canSend;
  final DateTime? updatedAt;
  final bool unread;
  final String status;
  final String? model, reasoning, nativeID;
}

class SessionMessage implements ConversationTraceRecord {
  const SessionMessage(
    this.id,
    this.role,
    this.text, {
    this.turn,
    this.progress = false,
    this.truncated = false,
    this.imageCount = 0,
    this.files = const [],
    this.step,
    this.runDurationMs,
    this.timestamp,
  });
  factory SessionMessage.parse(Json json) => SessionMessage(
    field(json, 'id'),
    field(json, 'role'),
    json['role'] == 'activity' ? '' : json['text'] as String,
    step: json['role'] == 'activity' ? TimelineStep.parse(json) : null,
    runDurationMs: optionalCount(json, 'turn_duration_ms'),
    timestamp: _messageTimestamp(optionalCount(json, 'timestamp_ms')),
    turn: json['turn_id'] as String?,
    progress: json['phase'] == 'commentary',
    truncated: json['truncated'] == true,
    imageCount: min(optionalCount(json, 'image_count') ?? 0, 4),
    files: json['attachments'] == null
        ? const []
        : rows(json, 'attachments', MessageAttachment.parse),
  );
  @override
  final String id;
  @override
  final String role;
  final String text;
  @override
  final String? turn;
  @override
  final bool progress;
  @override
  final bool truncated;
  final int imageCount;
  final List<MessageAttachment> files;
  final TimelineStep? step;
  @override
  final int? runDurationMs;
  final DateTime? timestamp;

  @override
  bool get isProgress => progress;

  @override
  String get traceText =>
      role == 'user' ? codexUserMessageText(text, truncated: truncated) : text;

  @override
  TimelineActivity? get activity => step?.activity;

  @override
  TimelineFileChange? get changes => step?.changes;

  static DateTime? _messageTimestamp(int? ms) =>
      ms == null || ms > 8640000000000000
      ? null
      : DateTime.fromMillisecondsSinceEpoch(ms);
}

class MessageAttachment {
  const MessageAttachment(this.name, this.reference);
  factory MessageAttachment.parse(Json json) =>
      MessageAttachment(field(json, 'name'), field(json, 'reference'));
  final String name, reference;
}

class DraftAttachment {
  const DraftAttachment(this.id, this.name, this.bytes);

  factory DraftAttachment.parse(Json picked) {
    final bytes = picked['bytes'];
    if (bytes is! Uint8List || bytes.isEmpty || bytes.length > sizeLimit) {
      throw const SessionFailure('ATTACHMENT_SIZE');
    }
    return DraftAttachment(newRequestID(), field(picked, 'name'), bytes);
  }

  static const sizeLimit = 8 * 1024 * 1024;
  static const countLimit = 4;
  final String id;
  final String name;
  final Uint8List bytes;
}
