part of '../agentmate_sessions.dart';

class TimelineActivity {
  const TimelineActivity(
    this.kind,
    this.status,
    this.durationMs, {
    this.preview,
    this.hasDetails = false,
  });

  factory TimelineActivity.parse(Json json) => TimelineActivity(
    field(json, 'kind'),
    field(json, 'status'),
    optionalCount(json, 'duration_ms'),
    preview: optionalField(json, 'command_preview'),
    hasDetails: json['details'] == true,
  );

  final String kind;
  final String status;
  final int? durationMs;
  final String? preview;
  final bool hasDetails;
}

int? optionalCount(Json json, String key) {
  final value = json[key];
  if (value != null && (value is! int || value < 0)) {
    throw const SessionFailure('BAD_RESPONSE');
  }
  return value as int?;
}

class ChangedFile {
  const ChangedFile(this.path, this.kind, this.added, this.deleted);

  factory ChangedFile.parse(Json json) => ChangedFile(
    field(json, 'path'),
    field(json, 'kind'),
    optionalCount(json, 'added'),
    optionalCount(json, 'deleted'),
  );

  final String path;
  final String kind;
  final int? added;
  final int? deleted;
}

class TimelineFileChange {
  const TimelineFileChange(
    this.status,
    this.total,
    this.files, {
    this.created = 0,
    this.removed = 0,
  });

  factory TimelineFileChange.parse(Json json) {
    final files = json['files'] == null
        ? const <ChangedFile>[]
        : rows(json, 'files', ChangedFile.parse);
    final total = optionalCount(json, 'total');
    final created =
        optionalCount(json, 'created') ??
        files.where((file) => file.kind == 'add').length;
    final removed =
        optionalCount(json, 'removed') ??
        files.where((file) => file.kind == 'delete').length;
    if (total == null || total < files.length || total < created + removed) {
      throw const SessionFailure('BAD_RESPONSE');
    }
    return TimelineFileChange(
      field(json, 'status'),
      total,
      files,
      created: created,
      removed: removed,
    );
  }

  final String status;
  final int total;
  final List<ChangedFile> files;
  final int created;
  final int removed;
}

class TimelineStep {
  const TimelineStep(this.id, {this.activity, this.changes});

  factory TimelineStep.parse(Json json) {
    final activity = json['activity'];
    final changes = json['file_change'];
    if ((activity == null) == (changes == null)) {
      throw const SessionFailure('BAD_RESPONSE');
    }
    return TimelineStep(
      field(json, 'id'),
      activity: activity == null
          ? null
          : TimelineActivity.parse(object(activity)),
      changes: changes == null
          ? null
          : TimelineFileChange.parse(object(changes)),
    );
  }

  final String id;
  final TimelineActivity? activity;
  final TimelineFileChange? changes;

  String get status => activity?.status ?? changes!.status;
}

abstract interface class ConversationTraceRecord {
  String get id;
  String get role;
  String? get turn;
  int? get runDurationMs;
  bool get isProgress;
  bool get truncated;
  String get traceText;
  TimelineActivity? get activity;
  TimelineFileChange? get changes;
}
