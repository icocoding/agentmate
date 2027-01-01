import 'dart:async';
import 'dart:typed_data';

import 'package:flutter/material.dart';

import '../agentmate_sessions.dart';
import 'chat_image.dart';
import 'chat_style.dart';
import 'context_window.dart';
import 'codex_interactions.dart';
import 'conversation_attachments.dart';
import 'conversation_composer.dart';
import 'conversation_state.dart';
import 'conversation_view.dart';
import 'glass.dart';
import 'harness_metrics.dart';
import 'language.dart';
import 'message_body.dart';
import 'message_file_link.dart';
import 'message_files.dart';
import 'message_frame.dart';
import 'overlays.dart';
import 'thread_status.dart';
import 'timeline_record.dart';

/// Menu identifiers are private to this page. Extensions supply their own
/// callbacks and never replace built-in actions.
class ConversationMenuItem {
  const ConversationMenuItem(this.icon, this.label, this.invoke);
  final IconData icon;
  final String label;
  final VoidCallback invoke;
}

class ConversationExtension<T extends ConversationTraceRecord> {
  const ConversationExtension({
    this.header,
    this.menu = const [],
    this.beforeMessages,
    this.beforeComposer,
    this.messageAction,
  });
  final Widget? header, beforeMessages, beforeComposer;
  final List<ConversationMenuItem> menu;
  final Widget? Function(BuildContext context, T message)? messageAction;
}

typedef ConversationFile = ({String name, Uri reference});

/// Resolved lazily for a visible message. Asset access remains scoped to the
/// connection that supplied the message.
class MessageContent {
  const MessageContent({
    required this.body,
    required this.timestamp,
    required this.files,
    required this.imageCount,
    this.imageNames = const [],
    required this.copy,
    required this.expand,
    required this.openLink,
    required this.openFile,
    required this.loadImage,
    required this.loadNative,
    this.loadAttachment,
  });
  final String body;
  final DateTime? timestamp;
  final List<ConversationFile> files;
  final int imageCount;
  final List<String> imageNames;
  final Future<String> Function() copy;
  final VoidCallback expand;
  final Future<void> Function(Uri) openLink, openFile;
  final Future<Uint8List> Function(Uri) loadImage;
  final Future<Uint8List> Function(Uri)? loadAttachment;
  final Future<Uint8List> Function(int) loadNative;
}

class ConversationInput {
  const ConversationInput({
    required this.sending,
    required this.ready,
    required this.hasAttachments,
    required this.send,
    required this.settings,
    this.readOnly = false,
    this.hint,
    this.editing = false,
    this.cancelEdit,
    this.saveEdit,
    this.chips,
    this.activeTurn,
    this.steeringTurn,
    this.selectSteering,
  });
  final bool sending, ready, hasAttachments, readOnly, editing;
  final VoidCallback? send, cancelEdit, saveEdit;
  final String? hint;
  final ConversationSettingsRow settings;
  final Widget? chips;
  final String? activeTurn, steeringTurn;
  final ValueChanged<String?>? selectSteering;

  bool get canStartSteering =>
      activeTurn != null &&
      steeringTurn == null &&
      selectSteering != null &&
      !editing &&
      !sending &&
      !readOnly &&
      !hasAttachments;

  bool hasDraft(String text) => text.trim().isNotEmpty || hasAttachments;
  void submit(String text) {
    if (editing) {
      if (text.trim().isNotEmpty) saveEdit?.call();
    } else if (!sending && !readOnly && ready && hasDraft(text)) {
      send?.call();
    }
  }
}

/// Single conversation screen for local and relayed hosts. The adapters
/// supply operations and host-specific controls, not a second layout.
class ConversationView<T extends ConversationTraceRecord>
    extends StatelessWidget {
  const ConversationView({
    super.key,
    required this.session,
    required this.title,
    required this.subtitle,
    required this.hostName,
    required this.content,
    required this.refresh,
    required this.openFiles,
    required this.running,
    required this.composer,
    this.nativeID,
    this.customTitle,
    this.runningLabel,
    this.pendingStatus,
    this.pendingInteractions,
    this.watching,
    this.toggleWatch,
    this.leave,
    this.desktop,
    this.hasUnsentWork = false,
    this.stop,
    this.stopping = false,
    this.loading = false,
    this.loadingEarlier = false,
    this.usage,
    this.contextWindow,
    this.outgoing = const [],
    this.notices = const [],
    this.extensions = const [],
  });
  final ConversationState<StatefulWidget, T> session;
  final String title, subtitle, hostName;
  final String? nativeID, runningLabel, pendingStatus;
  final PendingInteractions? pendingInteractions;
  final Widget? customTitle;
  final bool running, stopping, loading, loadingEarlier;
  final bool? watching;
  final VoidCallback refresh, openFiles;
  final VoidCallback? toggleWatch, stop;
  final Future<Json> Function()? leave;
  final Future<Json> Function(bool checkStatus)? desktop;
  final bool hasUnsentWork;
  final ConversationInput? composer;
  final MessageContent Function(BuildContext, T) content;
  final Json? usage;
  final Object? contextWindow;
  final List<Widget> outgoing, notices;
  final List<ConversationExtension<T>> extensions;

  Future<void> _leave(BuildContext context, {bool desktop = false}) async {
    final route = ModalRoute.of(context);
    final navigator = Navigator.of(context);
    final messenger = ScaffoldMessenger.of(context);
    if (hasUnsentWork) {
      messenger.showSnackBar(
        SnackBar(
          content: Text(
            context.agmaText(
              '请先处理附件、待发送消息或正在编辑的排队消息。',
              'Finish handling attachments, pending messages or queue edits first.',
            ),
          ),
        ),
      );
      return;
    }
    var leaving = false;
    String? error;
    Future<void> confirm(BuildContext dialog, StateSetter update) async {
      update(() {
        leaving = true;
        error = null;
      });
      try {
        var reply = await (desktop ? this.desktop!(false) : leave!());
        while (desktop && reply['status'] == 'opening' && dialog.mounted) {
          await Future<void>.delayed(const Duration(seconds: 2));
          if (!dialog.mounted) return;
          reply = await this.desktop!(true);
        }
        if (!dialog.mounted) return;
        if (reply['status'] == 'busy')
          throw const SessionFailure('THREAD_BUSY');
        if (reply['status'] == 'timeout')
          throw const SessionFailure('DESKTOP_TIMEOUT');
        if (reply['status'] != (desktop ? 'opened' : 'left')) {
          throw const SessionFailure('BAD_RESPONSE');
        }
        Navigator.pop(dialog, true);
      } catch (failure) {
        if (!dialog.mounted) return;
        update(() {
          leaving = false;
          error = switch (failure) {
            CodedFailure(code: 'DESKTOP_TIMEOUT') => dialog.agmaText(
              '会话仍被占用，请关闭其他连接后重试。',
              'The conversation is still in use. Close other connections and retry.',
            ),
            CodedFailure(code: 'DESKTOP_UNAVAILABLE') => dialog.agmaText(
              '这台电脑无法在 Codex Desktop 打开此会话。',
              'This computer cannot open this conversation in Codex Desktop.',
            ),
            CodedFailure(code: 'THREAD_BUSY') => dialog.agmaText(
              '请等当前执行和排队消息结束后再离开会话。',
              'Wait for the current turn and queued messages to finish.',
            ),
            CodedFailure(code: 'LEAVE_UNSUPPORTED') => dialog.agmaText(
              '当前 Codex 版本不支持离开会话，请更新 Codex。',
              'Update Codex to leave this conversation.',
            ),
            CodedFailure(code: 'METHOD_NOT_SUPPORTED') => dialog.agmaText(
              '请更新电脑端 Proxy 后重试。',
              'Update the Proxy on your computer and try again.',
            ),
            CodedFailure(code: 'FORBIDDEN') => dialog.agmaText(
              '电脑未授权此会话操作。',
              'Your computer has not authorized this action.',
            ),
            _ when desktop => dialog.agmaText(
              '未能确认 Desktop 已打开会话，请检查电脑后重试。',
              'Could not confirm the Desktop handoff. Check your computer and retry.',
            ),
            _ => dialog.agmaText(
              '未能确认会话已释放，请检查连接后重试。',
              'Could not confirm release. Check the connection and try again.',
            ),
          };
        });
      }
    }

    final left = await showAgmaDialog<bool>(
      context: context,
      barrierDismissible: false,
      builder: (context) => StatefulBuilder(
        builder: (context, update) => PopScope(
          canPop: !leaving,
          child: AlertDialog(
            title: Text(
              desktop
                  ? context.agmaText('在Desktop打开', 'Open in Desktop')
                  : context.agmaText('离开会话', 'Leave conversation'),
            ),
            content: Text(
              error ??
                  (desktop
                      ? context.agmaText(
                          'Proxy 释放会话后，会在电脑上打开原会话。可能需要约 1 分钟，草稿保留在手机上。',
                          'Desktop will open the original conversation after the Proxy releases it. This may take about a minute. Your draft stays on your phone.',
                        )
                      : context.agmaText(
                          '离开后会保留聊天记录和草稿。Codex 可能需要约 1 分钟释放会话，之后点击「重试」继续。',
                          'Your history and draft will be saved. Codex may take about a minute to release the conversation. Then select Retry.',
                        )),
            ),
            actions: [
              TextButton(
                onPressed: leaving ? null : () => Navigator.pop(context),
                child: Text(context.agmaText('取消', 'Cancel')),
              ),
              FilledButton(
                onPressed: leaving ? null : () => confirm(context, update),
                child: Text(
                  desktop
                      ? (leaving
                            ? context.agmaText('正在交接…', 'Handing off…')
                            : context.agmaText('打开', 'Open'))
                      : leaving
                      ? context.agmaText('正在离开…', 'Leaving…')
                      : context.agmaText('离开', 'Leave'),
                ),
              ),
            ],
          ),
        ),
      ),
    );
    if (left != true || !context.mounted || route?.isCurrent != true) return;
    navigator.pop();
    messenger.showSnackBar(
      SnackBar(
        content: Text(
          desktop
              ? context.agmaText(
                  '已请求 Desktop 打开原会话。',
                  'Requested Desktop to open the original conversation.',
                )
              : context.agmaText(
                  '已离开会话。约 1 分钟后在 Codex 中点击「重试」。',
                  'Conversation left. Select Retry in Codex in about a minute.',
                ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    // Read the inset above the Scaffold, which consumes it for the body.
    final keyboardVisible = MediaQuery.viewInsetsOf(context).bottom > 0;
    final draft = composer;
    final extras = [for (final extension in extensions) ...extension.menu];
    final actions = <String, VoidCallback>{
      if (draft != null && draft.canStartSteering)
        'steer': () {
          draft.selectSteering!(draft.activeTurn);
          session.composerFocus.requestFocus();
        },
      'trace': session.openTrace,
      'project-files': openFiles,
      'refresh': refresh,
      'watch': ?toggleWatch,
      if (!stopping) 'stop': ?stop,
      if (desktop != null) 'desktop': () => _leave(context, desktop: true),
      if (leave != null) 'leave': () => _leave(context),
      for (final (i, item) in extras.indexed) 'extra-$i': item.invoke,
    };
    return ConversationPage(
      title: customTitle ?? ConversationTitle(title, subtitle),
      actions: [
        for (final extension in extensions) ?extension.header,
        if (pendingStatus != null || running)
          RunningConversation(
            switch (pendingStatus) {
              'approval' => context.agmaText('待审批', 'Approval required'),
              'input' => context.agmaText('等待输入', 'Waiting for input'),
              'requests' => context.agmaText('待处理', 'Pending'),
              _ => runningLabel ?? ThreadStatus.runningLabel(context),
            },
            onTap: pendingInteractions == null
                ? null
                : () => pendingInteractions!.open(context),
          ),
        ConversationActions(
          nativeID: nativeID,
          refreshEnabled: !session.loadingHistory,
          watching: watching,
          stopEnabled: stop == null ? null : !stopping,
          onSelected: (key) => actions[key]?.call(),
          extra: [
            if (actions.containsKey('steer'))
              AgmaAction(
                'steer',
                Icons.subdirectory_arrow_right,
                context.agmaText('引导当前执行', 'Steer current turn'),
              ),
            for (final (i, item) in extras.indexed)
              AgmaAction('extra-$i', item.icon, item.label),
            if (desktop != null)
              AgmaAction(
                'desktop',
                Icons.desktop_mac_rounded,
                context.agmaText('在Desktop打开', 'Open in Desktop'),
              ),
            if (leave != null)
              AgmaAction(
                'leave',
                Icons.exit_to_app_rounded,
                context.agmaText('离开会话', 'Leave conversation'),
              ),
          ],
        ),
      ],
      beforeHistory: [
        for (final extension in extensions) ?extension.beforeMessages,
      ],
      history: ConversationViewport(
        scroll: session.scroll,
        hasUnread: () => session.history.unread.isNotEmpty,
        latest: session.stayAtBottom,
        showUnread: session.showUnread,
        child: _timeline(context),
      ),
      afterHistory: [
        ClearGlass(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              ?session.historyNotice(context),
              ...notices,
              for (final extension in extensions) ?extension.beforeComposer,
              if (composer case final input?) ...[
                if (!input.editing) ?input.chips,
                if (!input.editing &&
                    input.steeringTurn != null &&
                    input.selectSteering != null)
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 14),
                    child: Row(
                      children: [
                        Expanded(
                          child: Text(
                            input.ready
                                ? context.agmaText(
                                    '引导当前执行',
                                    'Steer current turn',
                                  )
                                : context.agmaText(
                                    '原轮次已无法引导',
                                    'The previous turn can no longer be steered',
                                  ),
                          ),
                        ),
                        TextButton(
                          onPressed: input.sending || input.readOnly
                              ? null
                              : () => input.selectSteering!(null),
                          child: Text(
                            context.agmaText('更改发送方式', 'Change send mode'),
                          ),
                        ),
                      ],
                    ),
                  ),
              ],
            ],
          ),
        ),
        if (composer case final input?) ...[
          ConversationComposer(
            controller: session.input,
            keyboardVisible: keyboardVisible,
            focusNode: session.composerFocus,
            hint:
                input.hint ??
                (running ? context.agmaText('跟进', 'Follow up') : null),
            editing: input.editing,
            readOnly: input.readOnly,
            cancelEdit: input.cancelEdit,
            saveEdit: input.saveEdit,
            onChanged: (text) {
              if (!input.editing) session.saveText(text);
            },
            onSubmitted: input.submit,
            settings: input.settings.withAction(
              ValueListenableBuilder<TextEditingValue>(
                valueListenable: session.input,
                builder: (context, value, _) {
                  final draft = input.hasDraft(value.text);
                  if (stop != null && !input.sending && !draft) {
                    return StopConversationButton(
                      onPressed: stopping ? null : stop,
                    );
                  }
                  return SendArrow(
                    working: input.sending,
                    tooltip: input.sending
                        ? context.agmaText('发送中', 'Sending')
                        : draft && !input.ready
                        ? context.agmaText(
                            '等待本轮结束',
                            'Wait for this turn to finish',
                          )
                        : context.agmaText('发送追加消息', 'Send follow-up'),
                    send:
                        draft &&
                            input.ready &&
                            !input.sending &&
                            !input.readOnly
                        ? input.send
                        : null,
                  );
                },
              ),
              ring: ContextWindowRing.from(contextWindow ?? usage?['context']),
            ),
          ),
        ] else
          Padding(
            padding: const EdgeInsets.all(12),
            child: Row(
              children: [
                ConversationAttachmentMenu(
                  onSelected: null,
                  limit: AttachmentLimit.readOnly,
                ),
                Expanded(
                  child: Text(
                    context.agmaText(
                      '此会话为只读',
                      'This conversation is read only',
                    ),
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }

  Widget _timeline(BuildContext context) {
    // Keep timing-only reasoning in Trace. A hidden step must not split a
    // command group or move an optimistic message to the end of the chat.
    final pending = session.placeOutgoing(outgoing);
    final messages = <T>[];
    for (final item in session.history.timeline) {
      final activity = item.activity;
      if (activity != null &&
          activity.kind == 'reasoning' &&
          activity.status == 'completed' &&
          (activity.preview?.trim().isEmpty ?? true)) {
        final anchored = pending.remove(item.id);
        if (anchored != null)
          (pending[messages.lastOrNull?.id] ??= []).addAll(anchored);
        continue;
      }
      messages.add(item);
    }
    final metrics = session.history.unread.isEmpty ? usage : null;
    final footer = metrics == null ? 0 : 1;
    final earlier = session.history.olderCursor != null || loadingEarlier;
    if (messages.isEmpty && pending.isEmpty && footer == 0 && !earlier) {
      return Center(
        child: running
            ? Text(context.agmaText('等待回复…', 'Waiting for reply…'))
            : loading
            ? ConversationLoading(
                label: context.agmaText('正在载入会话', 'Loading conversation'),
              )
            : Text(
                context.agmaText(
                  '此会话暂无可显示的文字。',
                  'No messages to display in this conversation.',
                ),
              ),
      );
    }
    bool groupedActivity(T message) =>
        message.role == 'activity' &&
        message.activity?.kind != 'reasoning' &&
        message.activity?.status != 'inProgress';
    String? category(T row) => switch (row.activity?.kind) {
      'read' || 'command' => 'command',
      final other => other,
    };
    final starts = <int>[];
    final durations = <String, int>{};
    final firstWork = <String, int>{};
    for (final (i, message) in messages.indexed) {
      if (message.turn case final turn?) {
        if (message.role != 'user' && message.role != 'system') {
          firstWork.putIfAbsent(turn, () => i);
        }
        if (message.runDurationMs case final ms?) durations[turn] = ms;
      }
      if (i > 0 &&
          groupedActivity(message) &&
          !pending.containsKey(messages[i - 1].id) &&
          groupedActivity(messages[i - 1]) &&
          category(message) == category(messages[i - 1]) &&
          message.turn == messages[i - 1].turn)
        continue;
      starts.add(i);
    }
    // Store indices, not built history widgets, so long threads stay lazy.
    final rows = <({int? historyIndex, Widget? bubble})>[];
    void addPending(String? after) {
      for (final bubble in pending[after] ?? const <Widget>[]) {
        rows.add((historyIndex: null, bubble: bubble));
      }
    }

    addPending(null);
    for (final (index, start) in starts.indexed) {
      rows.add((historyIndex: index, bubble: null));
      addPending(messages[start].id);
    }
    const usageKey = ValueKey('harness-usage-footer');
    final indices = <Key, int>{if (metrics != null) usageKey: 0};
    for (final (index, row) in rows.indexed) {
      final key = row.historyIndex == null
          ? row.bubble?.key
          : ValueKey(messages[starts[row.historyIndex!]].id);
      if (key != null) indices[key] = footer + rows.length - index - 1;
    }
    return ConversationTimeline(
      scroll: session.scroll,
      onScroll: session.onScroll,
      itemCount: rows.length + footer + (earlier ? 1 : 0),
      findChildIndexCallback: (key) => indices[key],
      itemBuilder: (context, index) {
        if (metrics != null && index == 0)
          return HarnessUsageFooter(key: usageKey, usage: metrics);
        final slot = rows.length - 1 - (index - footer);
        if (slot < 0) {
          return Center(
            child: TextButton(
              onPressed: session.loadingHistory ? null : session.loadEarlier,
              child: Text(
                loadingEarlier
                    ? context.agmaText('正在读取…', 'Loading…')
                    : context.agmaText('加载更早消息', 'Load earlier messages'),
              ),
            ),
          );
        }
        if (rows[slot].bubble case final bubble?) return bubble;
        final row = rows[slot].historyIndex!;
        final start = starts[row];
        final end = row + 1 == starts.length
            ? messages.length
            : starts[row + 1];
        final message = messages[start];
        final duration = firstWork[message.turn] == start
            ? durations[message.turn]
            : null;
        final prior = start == 0 ? null : messages[start - 1];
        final child = message.role == 'activity' && !groupedActivity(message)
            ? TimelineEvent(
                activity: message.activity!,
                openTrace: session.openTrace,
              )
            : message.role == 'activity'
            ? TimelineActivities(
                items: [
                  for (final item in messages.getRange(start, end))
                    TimelineStep(
                      item.id,
                      activity: item.activity,
                      changes: item.changes,
                    ),
                ],
                read: session.readSteps,
                openCommand: session.openCommand,
                loadViewedImage: (i) =>
                    content(context, messages[start + i]).loadNative(0),
              )
            : _message(
                context,
                message,
                prior?.role == message.role && prior?.turn == message.turn,
              );
        return KeyedSubtree(
          key: ValueKey(message.id),
          child: duration == null
              ? child
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    TimelineRunTime(milliseconds: duration),
                    child,
                  ],
                ),
        );
      },
    );
  }

  Widget _message(BuildContext context, T message, bool grouped) {
    final own = message.role == 'user';
    final data = content(context, message);
    if (message.role == 'system') {
      return Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
        child: Semantics(
          label: context.agmaText('系统消息', 'System message'),
          child: Text(
            data.body,
            textAlign: TextAlign.center,
            style: Theme.of(context).textTheme.bodySmall?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      );
    }
    return MessageFrame(
      own: own,
      progress: message.isProgress,
      grouped: grouped,
      timestamp: data.timestamp,
      editDraft:
          own &&
              !message.truncated &&
              data.body.isNotEmpty &&
              data.files.isEmpty &&
              data.imageCount == 0
          ? () => session.draftAction(data.body)
          : null,
      readText: data.body.isNotEmpty || data.files.isNotEmpty
          ? data.copy
          : null,
      children: [
        if (data.body.isNotEmpty)
          Semantics(
            label: own ? context.agmaText('你', 'You') : hostName,
            child: MessageBody(
              text: data.body,
              openLink: data.openLink,
              openFile: data.openFile,
              loadImage: data.loadImage,
              isOwnMessage: own,
              isProgress: message.isProgress,
              selectable: !own && !message.isProgress,
            ),
          ),
        for (final file in data.files)
          if (isImageFile(file.name))
            ChatImage(
              key: ValueKey((message.id, file.reference)),
              label: file.name,
              load: () =>
                  (data.loadAttachment ?? data.loadImage)(file.reference),
            )
          else
            MessageFileLink(
              name: file.name,
              open: () => data.openFile(file.reference),
            ),
        if (data.imageCount > 0)
          NativeMessageImages(
            messageID: message.id,
            count: data.imageCount,
            names: data.imageNames,
            load: data.loadNative,
          ),
        if (message.truncated)
          TextButton(
            onPressed: data.expand,
            child: Text(context.agmaText('展开长消息', 'Expand long message')),
          ),
        for (final extension in extensions)
          ?extension.messageAction?.call(context, message),
      ],
    );
  }
}
