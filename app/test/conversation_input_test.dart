import 'dart:convert';

import 'package:agentmate_sessions/agentmate_sessions.dart';
import 'package:agentmate_sessions/ui/chat_image.dart';
import 'package:agentmate_sessions/ui/conversation_queue.dart';
import 'package:agentmate_sessions/ui/voice_input.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets(
    'dictation is opt-in and inserts at selection only after confirmation',
    (tester) async {
      const channel = MethodChannel('plugin.csdcorp.com/speech_to_text');
      final messenger = tester.binding.defaultBinaryMessenger;
      final calls = <String>[];
      messenger.setMockMethodCallHandler(channel, (call) async {
        calls.add(call.method);
        return true;
      });
      addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
      final saved = <String>[];
      final controller = TextEditingController(text: '查看项目')
        ..selection = const TextSelection.collapsed(offset: 2);
      final focus = FocusNode();
      addTearDown(focus.dispose);
      addTearDown(controller.dispose);
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: VoiceInput(
              controller: controller,
              focus: focus,
              save: saved.add,
            ),
          ),
        ),
      );
      expect(calls, isEmpty);
      await tester.tap(find.byTooltip('语音输入'));
      await tester.pumpAndSettle();
      expect(calls, contains('listen'));
      await messenger.handlePlatformMessage(
        channel.name,
        channel.codec.encodeMethodCall(
          MethodCall(
            'textRecognition',
            jsonEncode({
              'alternates': [
                {'recognizedWords': '当前', 'confidence': 1.0},
              ],
              'resultType': 2,
            }),
          ),
        ),
        (_) {},
      );
      await tester.pumpAndSettle();
      expect(controller.text, '查看项目');
      expect(saved, isEmpty);
      expect(find.text('当前'), findsOneWidget);
      await tester.tap(find.text('插入草稿'));
      await tester.pumpAndSettle();
      expect(saved, ['查看当前项目']);
      expect(controller.selection.baseOffset, 4);
      await tester.pumpWidget(const SizedBox.shrink());
    },
  );

  testWidgets(
    'optimistic image uses the matching local bytes and no relay label',
    (tester) async {
      final photo = DraftAttachment(
        'a',
        'photo.png',
        base64Decode(
          'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
        ),
      );
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: OutgoingConversationMessage(
              body: '图片',
              files: const ['photo.png', 'other.pdf'],
              status: '',
              previews: [photo],
            ),
          ),
        ),
      );
      await tester.pump();
      expect(find.byType(ChatImage), findsOneWidget);
      expect(
        await tester.widget<ChatImage>(find.byType(ChatImage)).load(),
        same(photo.bytes),
      );
      expect(find.text('other.pdf'), findsOneWidget);
      expect(find.text('photo.png'), findsNothing);
      expect(find.text(''), findsNothing);
    },
  );
}
