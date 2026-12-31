import 'package:agentmate_sessions/agma_ui.dart';
import 'package:agentmate_sessions/agentmate_sessions.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets(
    'writer ownership is independent of the host status and supports older replies',
    (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(320, 680);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.view.resetPhysicalSize);
      for (final (owner, label) in [
        ('desktop', '持有方 · Desktop'),
        ('proxy', '持有方 · Proxy'),
        ('other', '持有方 · 其他进程'),
        ('none', '无人持有'),
        ('unknown', '持有方待查'),
        ('unexpected', '持有方待查'),
        (null, null),
      ]) {
        final thread = SessionThread.parse({
          'id': 'id',
          'title': 'Test',
          'run_status': 'not_loaded',
          'execution_host': 'desktop',
          if (owner != null) 'writer_owner': owner,
        });
        await tester.pumpWidget(
          MaterialApp(
            home: Scaffold(
              body: ThreadTile(
                thread.title,
                subtitle: '今天 12:00',
                onTap: null,
                trailing: ThreadStatus(
                  thread.status,
                  writerOwner: thread.writerOwner,
                  unread: true,
                ),
              ),
            ),
          ),
        );
        if (label != null) expect(find.text(label), findsOneWidget);
        expect(find.text('运行状态待查'), findsOneWidget);
        if (label == null) expect(find.text('持有方 · Desktop'), findsNothing);
        expect(find.text('运行中'), findsNothing);
        expect(find.text('未读'), findsOneWidget);
        expect(tester.takeException(), isNull);
      }
    },
  );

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
