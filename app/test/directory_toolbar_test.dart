import 'dart:async';

import 'package:agentmate_sessions/agma_ui.dart';
import 'package:flutter/cupertino.dart' show CupertinoActivityIndicator;
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  for (final platform in [TargetPlatform.android, TargetPlatform.iOS]) {
    testWidgets(
      'refresh stays between toolbar and content on ${platform.name}',
      (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = const Size(390, 760);
        tester.view.padding = const FakeViewPadding(top: 44);
        addTearDown(tester.view.reset);
        final gate = Completer<void>();
        var calls = 0;
        await tester.pumpWidget(
          MaterialApp(
            theme: agmaTheme(Brightness.dark).copyWith(platform: platform),
            home: ProjectDirectoryPage(
              drawer: platform == TargetPlatform.iOS ? const Drawer() : null,
              title: const ProjectTitle('DSH', loading: false, errorCode: null),
              onRefresh: () {
                calls++;
                return gate.future;
              },
              rows: const [SizedBox(height: 68, child: Text('First'))],
            ),
          ),
        );
        final bar = tester.getRect(find.byType(AppBar));
        final first = find.text('First');
        final y = tester.getTopLeft(first).dy;
        expect(bar.height, 44 + 52);
        final badge = tester.getRect(find.text('在线'));
        // The capsule has 8 logical pixels of internal padding.
        expect(bar.right - badge.right, 20 + 8);
        final pull = await tester.startGesture(tester.getCenter(first));
        for (var i = 0; i < 16; i++) {
          await pull.moveBy(const Offset(0, 16));
          await tester.pump(const Duration(milliseconds: 16));
        }
        expect(tester.getTopLeft(first).dy, greaterThan(y + 76));
        await pull.up();
        for (var i = 0; i < 45; i++) {
          await tester.pump(const Duration(milliseconds: 16));
        }
        expect(calls, 1);
        expect(tester.getRect(find.byType(AppBar)), bar);
        expect(tester.getRect(find.text('在线')), badge);
        final spinner = tester.getRect(find.byType(CupertinoActivityIndicator));
        expect(spinner.top, greaterThanOrEqualTo(bar.bottom));
        expect(spinner.bottom, lessThan(tester.getTopLeft(first).dy));
        gate.complete();
        await tester.pumpAndSettle();
        expect(tester.getTopLeft(first).dy, closeTo(y, .5));
        expect(find.byType(CupertinoActivityIndicator), findsNothing);
        expect(calls, 1);
      },
    );
  }

  testWidgets(
    'narrow DSH header keeps connection status and action accessible',
    (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(320, 640);
      addTearDown(tester.view.reset);
      for (final scale in [1.0, 1.3, 1.5, 2.0]) {
        await tester.pumpWidget(
          MaterialApp(
            theme: agmaTheme(Brightness.light),
            home: MediaQuery(
              data: MediaQueryData(textScaler: TextScaler.linear(scale)),
              child: ProjectDirectoryPage(
                drawer: const Drawer(),
                title: const ProjectTitle(
                  '开发机 · DeepSeek Harness Desktop',
                  loading: false,
                  errorCode: null,
                ),
                actions: [
                  IconButton(
                    onPressed: () {},
                    icon: const Icon(Icons.account_balance_wallet_outlined),
                  ),
                ],
                rows: const [],
                onRefresh: () async {},
              ),
            ),
          ),
        );
        final bar = tester.getRect(find.byType(AppBar));
        final status = tester.getRect(find.text('在线'));
        expect(find.text('开发机 · DeepSeek Harness Desktop'), findsOneWidget);
        expect(bar.height, lessThan(90));
        expect(status.bottom, lessThanOrEqualTo(bar.bottom));
        expect(
          tester.getTopLeft(find.byType(IconButton).last).dx - status.right,
          8 + 8,
        );
        expect(tester.takeException(), isNull);
      }
    },
  );
}
