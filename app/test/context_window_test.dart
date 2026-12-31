import 'package:agentmate_sessions/ui/context_window.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test(
    'Missing, invalid or cumulative token counts do not imply an empty window',
    () {
      for (final data in [
        null,
        {'size': 0, 'used': 0},
        {'size': 100, 'used': -1},
        {'size': 100, 'used': '25'},
        {'size': 100, 'total': 25},
        {'last_request_input': 25, 'context_window': 100},
      ]) {
        expect(ContextWindowRing.from(data), isNull);
      }
    },
  );

  testWidgets('New observations can shrink the ring after compaction', (
    tester,
  ) async {
    for (final (used, expected) in [(120, 1.0), (30, .3), (0, 0.0)]) {
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: ContextWindowRing.from({'size': 100, 'used': used}),
          ),
        ),
      );
      final ring = tester.widget<CircularProgressIndicator>(
        find.byType(CircularProgressIndicator),
      );
      expect(ring.value, expected);
    }
  });
}
