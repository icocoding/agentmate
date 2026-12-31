import 'dart:async';

import 'package:flutter/material.dart';
import 'package:speech_to_text/speech_to_text.dart';

import 'language.dart';
import 'overlays.dart';

/// Keep partial transcriptions separate from the draft until explicitly accepted.
class VoiceInput extends StatelessWidget {
  const VoiceInput({
    super.key,
    required this.controller,
    required this.save,
    required this.focus,
  });
  final TextEditingController controller;
  final ValueChanged<String> save;
  final FocusNode focus;

  @override
  Widget build(BuildContext context) => IconButton(
    tooltip: context.agmaText('语音输入', 'Dictate'),
    icon: const Icon(Icons.mic_none_rounded, size: 22),
    onPressed: () async {
      focus.unfocus();
      final words = await showAgmaSheet<String>(
        context: context,
        showDragHandle: true,
        builder: (_) => const _Dictation(),
      );
      if (!context.mounted || words == null || words.isEmpty) return;
      final value = controller.value;
      final range = value.selection.isValid
          ? value.selection
          : TextSelection.collapsed(offset: value.text.length);
      controller.value = value
          .replaced(range, words)
          .copyWith(
            selection: TextSelection.collapsed(
              offset: range.start + words.length,
            ),
            composing: TextRange.empty,
          );
      save(controller.text);
      focus.requestFocus();
    },
  );
}

class _Dictation extends StatefulWidget {
  const _Dictation();
  @override
  State<_Dictation> createState() => _DictationState();
}

class _DictationState extends State<_Dictation> with WidgetsBindingObserver {
  final speech = SpeechToText();
  String words = '';
  bool ended = false, failed = false, ready = false;
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) unawaited(start());
    });
  }

  void finish({bool error = false}) {
    if (mounted)
      setState(() {
        ended = true;
        failed = failed || error;
      });
  }

  Future<void> start() async {
    try {
      final available = await speech.initialize();
      if (!mounted || ended || ModalRoute.of(context)?.isCurrent != true)
        return;
      if (!available) {
        finish(error: true);
        return;
      }
      speech.errorListener = (_) => finish(error: true);
      speech.statusListener = (s) {
        if (s == SpeechToText.doneStatus) finish();
      };
      await speech.listen(
        listenOptions: SpeechListenOptions(
          listenMode: ListenMode.dictation,
          autoPunctuation: true,
          cancelOnError: true,
          listenFor: const Duration(seconds: 60),
        ),
        onResult: (result) {
          if (mounted)
            setState(() {
              words = result.recognizedWords;
              if (result.finalResult) ended = true;
            });
        },
      );
      if (mounted) setState(() => ready = true);
    } catch (_) {
      finish(error: true);
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.paused ||
        state == AppLifecycleState.hidden) {
      finish();
      unawaited(speech.cancel());
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    speech.errorListener = null;
    speech.statusListener = null;
    unawaited(speech.cancel());
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => SafeArea(
    child: SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            failed
                ? context.agmaText(
                    '语音输入不可用，请检查权限和系统语音识别设置。',
                    'Check your microphone and speech recognition settings.',
                  )
                : ended
                ? context.agmaText('听写结束', 'Dictation ended')
                : ready
                ? context.agmaText('正在听…', 'Listening…')
                : context.agmaText('正在准备听写…', 'Preparing dictation…'),
            style: Theme.of(context).textTheme.titleMedium,
          ),
          const SizedBox(height: 12),
          Text(
            words.isNotEmpty
                ? words
                : context.agmaText(
                    '识别结果仅插入草稿，不会自动发送。',
                    'Dictation will only be inserted into the draft.',
                  ),
          ),
          const SizedBox(height: 14),
          Wrap(
            alignment: WrapAlignment.end,
            spacing: 8,
            children: [
              TextButton(
                onPressed: () => Navigator.pop(context),
                child: Text(context.agmaText('取消', 'Cancel')),
              ),
              if (!ended && ready)
                TextButton(
                  onPressed: () async {
                    try {
                      await speech.stop();
                      finish();
                    } catch (_) {
                      finish(error: true);
                    }
                  },
                  child: Text(context.agmaText('停止听写', 'Stop dictation')),
                ),
              FilledButton(
                onPressed: words.trim().isEmpty
                    ? null
                    : () => Navigator.pop(context, words.trim()),
                child: Text(context.agmaText('插入草稿', 'Insert into draft')),
              ),
            ],
          ),
        ],
      ),
    ),
  );
}
