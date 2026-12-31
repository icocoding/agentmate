part of '../agentmate_sessions.dart';

const _replyTag = '<send_user_message_question_reply>';
const _replyEndTag = '</send_user_message_question_reply>';
final _codexRequestHeader = RegExp(
  r'^(?:[ \t]*\r?\n)*(?:#{1,6}[ \t]+)?'
  r'(?:Files mentioned by the user|Response annotations|Referenced chats with Codex)'
  r':[ \t]*(?:\r?\n|$)',
  caseSensitive: false,
);
final _codexRequestMarker = RegExp(
  r'^(?:#{1,6}[ \t]+)?My request:[ \t]*(?:\r?\n|$)',
  caseSensitive: false,
  multiLine: true,
);
final _blankLines = RegExp(r'^(?:[ \t]*\r?\n)+');
final _browserCompletion = RegExp(
  r'^[ \t]*(?:::|：：)browser-complete\{title=("(?:[^"\\]|\\.)*")\}[ \t]*$',
);

/// The browser reports its completion as a standalone directive. Preserve
/// literal examples in fenced code and leave the stored message untouched.
String codexAssistantMessageText(String text) {
  if (!text.contains('browser-complete')) return text;
  String? fence;
  return text
      .split('\n')
      .map((line) {
        final trimmed = line.trimLeft();
        if (fence != null) {
          if (trimmed.startsWith(fence!)) fence = null;
          return line;
        }
        if (trimmed.startsWith('~~~') || trimmed.startsWith('```')) {
          fence = trimmed.substring(0, 3);
          return line;
        }
        final match = _browserCompletion.firstMatch(line.trimRight());
        if (match == null) return line;
        try {
          final title = (jsonDecode(match[1]!) as String).trim();
          return title.isEmpty ? line : title;
        } on FormatException {
          return line;
        }
      })
      .join('\n');
}

String codexUserMessageText(String text, {bool truncated = false}) {
  if (_codexRequestHeader.hasMatch(text)) {
    final marker = _codexRequestMarker.firstMatch(text);
    if (marker != null) {
      return text.substring(marker.end).replaceFirst(_blankLines, '');
    }
    if (truncated) return '';
  }
  return _questionReply(text);
}

String _questionReply(String text) {
  final wrapped = text.trim();
  if (!wrapped.startsWith(_replyTag)) return text;
  if (!wrapped.endsWith(_replyEndTag)) return '确认回复';
  final payload = wrapped.substring(
    _replyTag.length,
    wrapped.length - _replyEndTag.length,
  );
  try {
    final decoded = jsonDecode(payload);
    if (decoded is List && decoded.isNotEmpty) {
      final answers = <String>[];
      for (final row in decoded) {
        if (row is! Json ||
            row['questionItemId'] is! String ||
            row['answer'] is! String) {
          return '确认回复';
        }
        final answer = (row['answer'] as String).trim();
        if (answer.isNotEmpty) answers.add(answer);
      }
      if (answers.isNotEmpty) return answers.join('\n\n');
    }
  } on FormatException {
    return '确认回复';
  }
  return '确认回复';
}

String copyConversationText(String text, Iterable<String> filenames) =>
    [text, ...filenames].where((part) => part.isNotEmpty).join('\n');
