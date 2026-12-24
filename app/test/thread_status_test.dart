import 'package:agentmate_sessions/agma_ui.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('DSH Desktop status is compact and keeps its tooltip', (
    tester,
  ) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: Center(child: ThreadStatus('desktop', unread: true)),
        ),
      ),
    );

    expect(find.text('DSH Desktop 使用中'), findsNothing);
    expect(find.text('使用中'), findsOneWidget);
    expect(find.byIcon(Icons.desktop_mac_outlined), findsOneWidget);
    expect(find.byTooltip('DSH Desktop 使用中 · 有未读消息'), findsOneWidget);
    expect(tester.getSize(find.byType(ThreadStatus)).width, lessThan(80));
  });
}
