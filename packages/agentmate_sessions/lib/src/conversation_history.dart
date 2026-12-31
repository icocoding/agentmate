part of '../agentmate_sessions.dart';

typedef ConversationHistoryPage = ({String method, Json data});

/// Older hosts may only implement a subset of the read methods. Cursors
/// belong to the method which issued them and must never cross that boundary.
Future<ConversationHistoryPage> fetchConversationHistory(
  Future<Json> Function(String, Json) invoke,
  Json request, {
  required List<String> methods,
  required bool Function(CodedFailure) unsupported,
  String method = 'threads.read_progress',
}) async {
  var params = request;
  var index = methods.indexOf(method);
  if (index < 0) throw ArgumentError.value(method, 'method');
  while (true) {
    try {
      return (
        method: methods[index],
        data: await invoke(methods[index], params),
      );
    } on CodedFailure catch (error) {
      if (index + 1 >= methods.length || !unsupported(error)) rethrow;
      index++;
      params = {...request}
        ..remove('older_cursor')
        ..remove('newer_cursor');
    }
  }
}

class ConversationHistory<T extends ConversationTraceRecord> {
  final List<T> messages = [];
  final List<T> unread = [];
  // Transient events are never persisted or used as pagination anchors.
  List<T> live = const [];
  List<T> get timeline {
    if (live.isEmpty || unread.isNotEmpty) return messages;
    final seen = messages.map((m) => m.id).toSet();
    return [
      ...messages,
      for (final m in live)
        if (seen.add(m.id)) m,
    ];
  }

  String? olderCursor;
  String? newerCursor;
  bool loaded = false;

  void showLatest(List<T> items, String? older, String? newer) {
    final seen = <String>{};
    messages
      ..clear()
      ..addAll(items.where((item) => seen.add(item.id)));
    unread.clear();
    olderCursor = older;
    newerCursor = newer;
    loaded = true;
  }

  /// Keeps the older loaded prefix only when the fresh page connects to it.
  bool refreshLatest(
    List<T> items,
    String? older,
    String? newer, {
    required bool resetOlderCursor,
  }) {
    final previous = [...messages, ...unread];
    final first = items.firstOrNull?.id;
    final splice = first == null
        ? -1
        : previous.indexWhere((item) => item.id == first);
    final replacement = splice > 0
        ? [...previous.take(splice), ...items]
        : items;
    final cursor = splice > 0 && !resetOlderCursor ? olderCursor : older;
    showLatest(replacement, cursor, newer);
    return splice >= 0;
  }

  void updateAnchor(T anchor) {
    for (final list in [messages, unread]) {
      final index = list.indexWhere((item) => item.id == anchor.id);
      if (index >= 0) {
        list[index] = anchor;
        return;
      }
    }
  }

  void showEarlier(List<T> items, String? older) {
    final seen = {
      ...messages.map((item) => item.id),
      ...unread.map((item) => item.id),
    };
    messages.insertAll(0, items.where((item) => seen.add(item.id)));
    olderCursor = olderCursor == older ? null : older;
  }

  void receive(List<T> items, String? newer, {required bool atBottom}) {
    if (atBottom) readUnread();
    final seen = {
      ...messages.map((item) => item.id),
      ...unread.map((item) => item.id),
    };
    final additions = items.where((item) => seen.add(item.id));
    if (atBottom) {
      messages.addAll(additions);
    } else {
      unread.addAll(additions);
    }
    newerCursor = newer ?? newerCursor;
  }

  void readUnread() {
    messages.addAll(unread);
    unread.clear();
  }

  // Snapshot-only hosts can update an existing row without an anchor cursor.
  void mergeSnapshot(List<T> items, String? older, {required bool atBottom}) {
    if (!loaded) {
      showLatest(items, older, null);
      return;
    }
    final updates = {for (final item in items) item.id: item};
    for (final list in [messages, unread]) {
      for (var i = 0; i < list.length; i++) {
        final updated = updates.remove(list[i].id);
        if (updated != null) list[i] = updated;
      }
    }
    receive(updates.values.toList(), null, atBottom: atBottom);
  }
}
