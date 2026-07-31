import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:scorecard_client/models/scorecard.dart';
import 'package:scorecard_client/widgets/scorecard_grid.dart';

Score score(int hole, {String? zone, int? putts}) => Score.fromJson({
      'id': 'score-$hole',
      'hole_id': 'hole-$hole',
      'hole_number': hole,
      'par': 4,
      'yards': 400,
      'enter_zone_result': zone,
      'down_in_three_result': null,
      'short_putt_result': null,
      'total_putts': putts,
      'total_strokes': null,
    });

Future<void> pumpGrid(
  WidgetTester tester,
  List<Score> scores, {
  ValueChanged<int>? onSelectHole,
}) async {
  await tester.pumpWidget(MaterialApp(
    home: Scaffold(
      body: ScorecardGrid(scores: scores, onSelectHole: onSelectHole),
    ),
  ));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('draws the graded marks and totals the nine', (tester) async {
    await pumpGrid(tester, [
      score(1, zone: 'CHECK', putts: 2),
      score(2, zone: 'O', putts: 1),
    ]);

    expect(find.text('✓'), findsOneWidget);
    expect(find.text('O'), findsOneWidget);
    // Par 4 twice, and the putts summed across the nine.
    expect(find.text('8'), findsOneWidget);
    expect(find.text('3'), findsOneWidget);
  });

  testWidgets('an unrecorded category reads as nothing recorded, not as a miss',
      (tester) async {
    await pumpGrid(tester, [score(1)]);

    // A blank would look like an oversight and an X would be a lie.
    expect(find.text('·'), findsWidgets);
    expect(find.text('✗'), findsNothing);
  });

  testWidgets('tapping a hole column reports the hole number', (tester) async {
    int? tapped;
    await pumpGrid(
      tester,
      [score(1), score(2)],
      onSelectHole: (hole) => tapped = hole,
    );

    await tester.tap(find.text('2'));
    await tester.pumpAndSettle();

    expect(tapped, 2);
  });

  testWidgets('splits eighteen holes into an out and an in nine', (tester) async {
    await pumpGrid(tester, [for (var i = 1; i <= 18; i++) score(i)]);

    expect(find.text('Out'), findsOneWidget);
    expect(find.text('In'), findsOneWidget);
  });
}
