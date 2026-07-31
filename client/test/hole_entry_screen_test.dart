import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:scorecard_client/api/client.dart';
import 'package:scorecard_client/models/scorecard.dart';
import 'package:scorecard_client/screens/hole_entry_screen.dart';
import 'package:scorecard_client/state/round_store.dart';

Map<String, dynamic> scoreJson(int hole, {String? zone}) => {
      'id': 'score-$hole',
      'hole_id': 'hole-$hole',
      'hole_number': hole,
      'par': 4,
      'yards': 400 + hole,
      'enter_zone_result': zone,
      'down_in_three_result': null,
      'short_putt_result': null,
      'total_putts': null,
      'total_strokes': null,
    };

Scorecard cardWith({String? holeOneZone}) => Scorecard.fromJson({
      'id': 'card-1',
      'course_id': 'course-1',
      'user_id': 'user-1',
      'date': '2026-07-30',
      'status': 'IN_PROGRESS',
      'scores': [
        scoreJson(1, zone: holeOneZone),
        scoreJson(2),
      ],
    });

/// Pumps the real screen so a wiring mistake between a tap and the request body
/// fails here rather than on a golf course.
Future<RoundStore> pumpHoleEntry(
  WidgetTester tester, {
  required http.Client client,
  Scorecard? card,
}) async {
  final store = RoundStore(
    ScorecardApi(httpClient: client, baseUrl: 'http://test.local'),
    card ?? cardWith(),
  );

  await tester.pumpWidget(MaterialApp(home: HoleEntryScreen(store: store)));
  await tester.pumpAndSettle();
  return store;
}

void main() {
  testWidgets('renders the first hole with its par and yardage', (tester) async {
    final client = MockClient((_) async => http.Response('{}', 200));
    await pumpHoleEntry(tester, client: client);

    expect(find.text('Hole 1'), findsWidgets);
    expect(find.text('Par 4'), findsOneWidget);
    expect(find.text('401 yds'), findsOneWidget);
    // Par 4 means two shots to reach the zone.
    expect(find.textContaining('in 2 shots'), findsOneWidget);
  });

  testWidgets('tapping a grade PATCHes just that field', (tester) async {
    Map<String, dynamic>? sentBody;
    String? sentMethod;

    final client = MockClient((request) async {
      sentMethod = request.method;
      sentBody = jsonDecode(request.body) as Map<String, dynamic>;
      return http.Response(jsonEncode(scoreJson(1, zone: 'CHECK')), 200);
    });

    await pumpHoleEntry(tester, client: client);

    // The first ✓ on screen belongs to "Enter scoring zone".
    await tester.tap(find.text('✓').first);
    await tester.pumpAndSettle();

    expect(sentMethod, 'PATCH');
    expect(sentBody, {'enter_zone_result': 'CHECK'});
  });

  testWidgets('re-tapping the selected grade clears it with an explicit null',
      (tester) async {
    Map<String, dynamic>? sentBody;

    final client = MockClient((request) async {
      sentBody = jsonDecode(request.body) as Map<String, dynamic>;
      return http.Response(jsonEncode(scoreJson(1)), 200);
    });

    await pumpHoleEntry(tester, client: client, card: cardWith(holeOneZone: 'CHECK'));

    await tester.tap(find.text('✓').first);
    await tester.pumpAndSettle();

    // Present and null, not absent — this is what undoes a mis-tap.
    expect(sentBody!.containsKey('enter_zone_result'), isTrue);
    expect(sentBody!['enter_zone_result'], isNull);
  });

  testWidgets('a rejected write is rolled back and surfaced', (tester) async {
    final client = MockClient((_) async => http.Response(
          jsonEncode({
            'error': {
              'code': 'scorecard_published',
              'message': 'a published scorecard can no longer be edited',
            }
          }),
          409,
        ));

    final store = await pumpHoleEntry(tester, client: client);

    await tester.tap(find.text('✓').first);
    await tester.pumpAndSettle();

    // The optimistic value must not survive a server rejection.
    expect(store.card.scores.first.enterZoneResult, isNull);
    expect(find.textContaining('Not saved'), findsOneWidget);
  });

  testWidgets('the next button walks the round one hole at a time', (tester) async {
    final client = MockClient((_) async => http.Response('{}', 200));
    await pumpHoleEntry(tester, client: client);

    expect(find.text('401 yds'), findsOneWidget);

    await tester.tap(find.byTooltip('Next hole'));
    await tester.pumpAndSettle();

    // Hole 2's yardage on screen is the proof the page actually moved.
    expect(find.text('402 yds'), findsOneWidget);

    await tester.tap(find.byTooltip('Previous hole'));
    await tester.pumpAndSettle();

    expect(find.text('401 yds'), findsOneWidget);
  });

  testWidgets('stepping past either end of the round is disabled', (tester) async {
    final client = MockClient((_) async => http.Response('{}', 200));
    await pumpHoleEntry(tester, client: client);

    // byTooltip finds the tooltip the button builds, not the button itself.
    IconButton buttonFor(String tooltip) => tester.widget<IconButton>(
          find.ancestor(
            of: find.byTooltip(tooltip),
            matching: find.byType(IconButton),
          ),
        );

    // Two-hole card: back is dead on the first, forward on the last.
    expect(buttonFor('Previous hole').onPressed, isNull);
    expect(buttonFor('Next hole').onPressed, isNotNull);

    await tester.tap(find.byTooltip('Next hole'));
    await tester.pumpAndSettle();

    expect(buttonFor('Previous hole').onPressed, isNotNull);
    expect(buttonFor('Next hole').onPressed, isNull);
  });

  testWidgets('progress counts holes with all four grades', (tester) async {
    final client = MockClient((_) async => http.Response('{}', 200));
    await pumpHoleEntry(tester, client: client);

    // Neither hole is fully graded yet.
    expect(find.text('0/2'), findsOneWidget);
  });
}
