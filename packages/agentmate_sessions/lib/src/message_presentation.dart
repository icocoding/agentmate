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
