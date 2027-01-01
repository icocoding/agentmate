import 'package:agma_community/demo.dart';
import 'package:agentmate_sessions/ui/language.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  testWidgets('offline demo sends locally and resets when reopened', (
    tester,
  ) async {
    await tester.pumpWidget(
      const MaterialApp(home: Scaffold(body: DemoEntry())),
    );
    Future<void> tap(Finder target) async {
      await tester.tap(target);
      await tester.pumpAndSettle();
    }

    await tap(find.text('体验演示项目'));
    expect(find.text('本地演示'), findsOneWidget);
    expect(find.text('在线'), findsNothing);
    await tap(find.text('演示 · 检查温度显示'));
    await tester.enterText(find.byType(TextField), '查看示例数据');
    await tester.pump();
    await tap(find.byTooltip('发送追加消息'));
    expect(find.text('查看示例数据'), findsOneWidget);
    expect(find.textContaining('示例回复：已收到'), findsOneWidget);
    await tap(find.byTooltip('会话操作'));
    await tap(find.text('项目文件'));
    expect(find.text('weather.json'), findsOneWidget);
    for (var i = 0; i < 3; i++) {
      await tester.pageBack();
      await tester.pumpAndSettle();
    }
    await tap(find.text('体验演示项目'));
    await tap(find.text('演示 · 检查温度显示'));
    expect(find.text('查看示例数据'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('the English demo has a local status instead of Online', (
    tester,
  ) async {
    SharedPreferences.setMockInitialValues({});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);
    await tester.pumpWidget(
      AgmaLanguageHost(
        builder: (locale) => MaterialApp(
          locale: locale,
          home: const Scaffold(body: DemoEntry()),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Try a demo project'));
    await tester.pumpAndSettle();
    expect(find.text('Offline demo'), findsOneWidget);
    expect(find.text('Online'), findsNothing);
  });
}
