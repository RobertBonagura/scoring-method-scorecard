import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:scorecard_client/api/client.dart';
import 'package:scorecard_client/main.dart';

void main() {
  testWidgets('the app builds its theme', (tester) async {
    // The theme is built in ScorecardApp.build, so nothing below it exercises
    // it — a bad theme is invisible to every other test here and shows up only
    // as a crash on launch. This pumps the real root widget for that reason.
    final api = ScorecardApi(
      httpClient: MockClient((_) async => http.Response('[]', 200)),
      baseUrl: 'http://test.local',
    );

    await tester.pumpWidget(ScorecardApp(api: api));
    await tester.pumpAndSettle();

    expect(tester.takeException(), isNull);

    // Scaled, not left at Material's default: the sizes live in the typography
    // geometry, which is the only place scaling them actually takes.
    final context = tester.element(find.byType(Scaffold));
    expect(Theme.of(context).textTheme.bodyMedium?.fontSize, greaterThan(14.0));
  });
}
