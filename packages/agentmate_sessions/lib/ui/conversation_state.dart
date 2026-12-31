import 'dart:async';

import 'package:flutter/material.dart';

import '../agentmate_sessions.dart';
import 'conversation_trace.dart';

/// The host chooses how to persist a destination. No credential or message
/// content is needed by the navigator.
class ConversationOpened extends Notification {
  const ConversationOpened(this.route, this.destination, this.refresh);
  final ModalRoute<dynamic> route;
  final Json destination;
  final ValueChanged<ConversationHistoryPage> refresh;
}

/// Session UI lifetime is independent of the protocol used to read the host.
abstract class ConversationState<
  W extends StatefulWidget,
  T extends ConversationTraceRecord
>
    extends State<W>
    with WidgetsBindingObserver {
  final history = ConversationHistory<T>();

  // Keep each pending bubble where it first appeared until history replaces it.
  final _anchors = <Key, String?>{};
  // The host assigns a permanent ID after the initial upload bubble appears.
  void adoptOutgoingAnchor(Key temporary, Key confirmed) {
    if (_anchors.containsKey(temporary)) {
      _anchors[confirmed] = _anchors.remove(temporary);
    }
  }

  Map<String?, List<Widget>> placeOutgoing(List<Widget> rows) {
    final keys = rows.map((row) => row.key).toSet();
    _anchors.removeWhere((key, _) => !keys.contains(key));
    if (rows.isEmpty) return {};
    final visible = history.messages.map((item) => item.id).toSet();
    final tail = history.messages.lastOrNull?.id;
    final groups = <String?, List<Widget>>{};
    for (final row in rows) {
      final key = row.key;
      final anchor = key == null || !history.loaded
          ? tail
          : _anchors.putIfAbsent(key, () => tail);
      final after = anchor == null || visible.contains(anchor) ? anchor : tail;
      (groups[after] ??= []).add(row);
    }
    return groups;
  }

  // Bound image retention to one conversation and at most two full uploads.
  final _previewsByReceipt = <String, List<DraftAttachment>>{};
  void rememberUpload(String id, List<DraftAttachment> files) {
    if (files.isEmpty) return;
    _previewsByReceipt[id] = files;
    while (_previewsByReceipt.length > 2) {
      _previewsByReceipt.remove(_previewsByReceipt.keys.first);
    }
  }

  List<DraftAttachment> uploadPreview(String id) =>
      _previewsByReceipt[id] ?? const [];

  final scroll = ScrollController();
  final composerFocus = FocusNode();
  late final input = TextEditingController(text: initialDraft);
  final _traceScroll = ScrollController();
  final _details = <String, TimelineStep>{};
  final traceRevision = ValueNotifier(0);
  bool _traceOpen = false;
  bool _foreground = true;
  late final Timer _timer;
  Timer? _afterSend;

  // The native history can lag the submission receipt. Do one early read,
  // coalescing rapid sends and respecting the normal foreground/backoff rules.
  void refreshAfterSend() {
    _afterSend?.cancel();
    _afterSend = Timer(const Duration(milliseconds: 800), () {
      if (!loadingHistory) pollCurrent();
    });
  }

  String get initialDraft;
  bool get activeExecution => false;
  // A separate desktop owner may report "not loaded" here even while new
  // steps are arriving. Follow activity without changing ownership or controls.
  int _followUntil = 0;
  void followProgress() => _followUntil = _timer.tick + 12;
  bool get pollingEnabled => true;
  void refreshConversation();
  bool get loadingHistory;
  void loadEarlier();
  void openCommand(String id);
  Future<String> readFull(String id);
  Future<List<TimelineStep>> Function(List<String>)? get readSteps;
  Widget? historyNotice(BuildContext context);
  bool get canReuseMessage;
  void saveText(String text);

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _timer = Timer.periodic(const Duration(seconds: 1), (timer) {
      if (!loadingHistory &&
          (activeExecution ||
              timer.tick <= _followUntil ||
              timer.tick % 4 == 0))
        pollCurrent();
    });
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (_foreground) pollCurrent();
  }

  void pollCurrent() {
    if (mounted &&
        _foreground &&
        pollingEnabled &&
        (_traceOpen || ModalRoute.of(context)?.isCurrent == true)) {
      refreshConversation();
    }
  }

  @override
  void dispose() {
    _afterSend?.cancel();
    _timer.cancel();
    WidgetsBinding.instance.removeObserver(this);
    scroll.dispose();
    _traceScroll.dispose();
    traceRevision.dispose();
    input.dispose();
    composerFocus.dispose();
    super.dispose();
  }

  bool get atBottom => !scroll.hasClients || scroll.offset < 12;

  void stayAtBottom() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && scroll.hasClients) scroll.jumpTo(0);
    });
    WidgetsBinding.instance.ensureVisualUpdate();
  }

  void showUnread() {
    if (history.unread.isNotEmpty) setState(history.readUnread);
    stayAtBottom();
  }

  bool onScroll(ScrollNotification n) {
    if (n.depth != 0) return false;
    if (n is ScrollEndNotification &&
        history.unread.isNotEmpty &&
        n.metrics.pixels <= n.metrics.minScrollExtent + 1) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && scroll.hasClients && scroll.offset <= 1) showUnread();
      });
    }
    final earlier = switch (n) {
      ScrollUpdateNotification e =>
        e.dragDetails != null && (e.scrollDelta ?? 0) > 0,
      OverscrollNotification e => e.dragDetails != null && e.overscroll > 0,
      _ => false,
    };
    if (earlier &&
        n.metrics.extentAfter < 160 &&
        history.olderCursor != null &&
        !loadingHistory) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && !loadingHistory && history.olderCursor != null)
          loadEarlier();
      });
    }
    return false;
  }

  VoidCallback? draftAction(String text) {
    if (!canReuseMessage) return null;
    return () {
      if (!mounted || !canReuseMessage) return;
      input.value = TextEditingValue(
        text: text,
        selection: TextSelection.collapsed(offset: text.length),
      );
      saveText(text);
      composerFocus.requestFocus();
    };
  }

  Future<void> openTrace() async {
    FocusScope.of(context).unfocus();
    _traceOpen = true;
    try {
      await Navigator.of(context).push<void>(
        MaterialPageRoute(
          builder: (_) => ConversationTracePage(
            body: ValueListenableBuilder<int>(
              valueListenable: traceRevision,
              builder: (context, _, _) => Column(
                children: [
                  ?historyNotice(context),
                  TimelineHistoryStats(history.timeline),
                  Expanded(
                    child: NotificationListener<ScrollNotification>(
                      onNotification: onScroll,
                      child: ConversationTraceList(
                        messages: history.timeline,
                        scroll: _traceScroll,
                        details: _details,
                        read: readSteps,
                        openCommand: openCommand,
                        more: history.olderCursor != null,
                        loading: loadingHistory,
                        loadEarlier: loadEarlier,
                        readFull: readFull,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      );
    } finally {
      _traceOpen = false;
    }
  }
}
