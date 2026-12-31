import 'package:agentmate_sessions/agma_ui.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';

void main() {
  for (final pending in [false, true]) {
    testWidgets('floating glass keeps original action, pending=$pending', (
      tester,
    ) async {
      var taps = 0;
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(390, 844);
      tester.view.padding = const FakeViewPadding(bottom: 34);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetPadding);
      await tester.pumpWidget(
        MaterialApp(
          theme: agmaTheme(pending ? Brightness.light : Brightness.dark),
          home: ProjectDirectoryPage(
            title: const Text('AgentMate'),
            rows: List.generate(
              24,
              (i) =>
                  SizedBox(key: ValueKey(i), height: 60, child: Text('会话 $i')),
            ),
            onRefresh: () async {},
            footer: StartConversationButton(
              pending: pending,
              onPressed: () => taps++,
            ),
          ),
        ),
      );
      final glass = find.descendant(
        of: find.byType(StartConversationButton),
        matching: find.byType(AgmaGlass),
      );
      expect(glass, findsOneWidget);
      expect(tester.widget<AgmaGlass>(glass).subtle, isTrue);
      final rect = tester.getRect(glass);
      expect(rect.right, 390 - 16);
      expect(rect.bottom, 844 - 34 - 12);
      expect(rect.height, StartConversationButton.height);
      expect(tester.widget<AgmaGlass>(glass).radius, rect.height / 2);
      expect(
        find.descendant(of: glass, matching: find.byIcon(Icons.edit_square)),
        findsOneWidget,
      );
      final label = find.text(pending ? '查看新会话请求' : '开启新会话');
      expect(find.descendant(of: glass, matching: label), findsOneWidget);
      final list = find.byType(AgmaDirectoryList);
      expect(tester.getBottomLeft(list).dy, 844);
      final before = tester.getTopLeft(find.text('会话 4')).dy;
      await tester.dragFrom(Offset(32, rect.center.dy), const Offset(0, -192));
      await tester.pumpAndSettle();
      expect(tester.getBottomLeft(list).dy, 844);
      expect(tester.getRect(glass), rect);
      expect(tester.getTopLeft(find.text('会话 4')).dy, lessThan(before));
      await tester.drag(list, const Offset(0, -1300));
      await tester.pumpAndSettle();
      expect(tester.getRect(glass), rect);
      expect(
        tester.getBottomLeft(find.byKey(const ValueKey(23))).dy,
        rect.top - 16,
      );
      await tester.tap(label);
      await tester.pumpAndSettle();
      expect(taps, 1);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets(
    'conversation titles stay on one line at normal and large text sizes',
    (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(320, 740);
      addTearDown(tester.view.reset);
      var opened = false;
      const longTitle = '这条会话的标题很长，超出屏幕宽度后需要在末尾显示省略号';
      Future<void> render(double scale) => tester.pumpWidget(
        MaterialApp(
          theme: agmaTheme(Brightness.dark),
          home: MediaQuery(
            data: MediaQueryData(textScaler: TextScaler.linear(scale)),
            child: ProjectDirectoryPage(
              title: const Text('AgentMate'),
              onRefresh: () async {},
              rows: [
                ThreadTile(
                  '检查本地 Proxy',
                  subtitle: '今天 08:12',
                  trailing: const ThreadStatus('running'),
                  onTap: () => opened = true,
                ),
                ThreadTile(
                  longTitle,
                  subtitle: '昨天 21:00 · 只读',
                  trailing: const ThreadStatus('approval', unread: true),
                  onTap: () {},
                ),
              ],
              footer: StartConversationButton(pending: true, onPressed: () {}),
            ),
          ),
        ),
      );
      await render(1);
      final rows = find.byType(ThreadTile);
      expect(tester.getSize(rows.first).height, inInclusiveRange(64, 72));
      void checkTitle() {
        final title = tester.renderObject<RenderParagraph>(
          find.text(longTitle),
        );
        expect(title.maxLines, 1);
        expect(title.overflow, TextOverflow.ellipsis);
        expect(title.didExceedMaxLines, isTrue);
      }

      checkTitle();
      expect(find.byType(ConnectionGlyph), findsNothing);
      final time = tester.getCenter(find.text('今天 08:12'));
      final status = tester.getCenter(find.text('运行中'));
      expect(status.dy, closeTo(time.dy, 1));
      expect(status.dx, greaterThan(time.dx));
      await tester.tap(find.text('运行中'));
      expect(opened, isTrue);
      await render(2);
      checkTitle();
      expect(find.text('未读'), findsOneWidget);
      expect(find.text('待审批'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );
}
