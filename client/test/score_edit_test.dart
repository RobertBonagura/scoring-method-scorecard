import 'package:flutter_test/flutter_test.dart';
import 'package:scorecard_client/api/client.dart';
import 'package:scorecard_client/models/scorecard.dart';

/// The PATCH body is where this client is easiest to break: the server treats an
/// omitted field and an explicit null differently, and serializing a whole model
/// would send nulls for untouched fields and wipe grades the player never
/// touched. These tests pin that down.
void main() {
  group('ScoreEdit.toJson', () {
    test('omits fields that were not mentioned', () {
      final body = const ScoreEdit(
        enterZoneResult: Patch(ZoneResult.check),
      ).toJson();

      expect(body, {'enter_zone_result': 'CHECK'});
      expect(body.containsKey('down_in_three_result'), isFalse);
      expect(body.containsKey('short_putt_result'), isFalse);
      expect(body.containsKey('total_putts'), isFalse);
      expect(body.containsKey('total_strokes'), isFalse);
    });

    test('sends an explicit null to clear a grade', () {
      final body = const ScoreEdit(
        enterZoneResult: Patch<ZoneResult>(null),
      ).toJson();

      // Present and null — not absent. This is what makes a mis-tap undoable.
      expect(body.containsKey('enter_zone_result'), isTrue);
      expect(body['enter_zone_result'], isNull);
    });

    test('distinguishes clearing one field from leaving another alone', () {
      final body = const ScoreEdit(
        enterZoneResult: Patch<ZoneResult>(null),
        totalPutts: Patch(2),
      ).toJson();

      expect(body, {'enter_zone_result': null, 'total_putts': 2});
    });

    test('sends zero rather than dropping it', () {
      // total_putts = 0 is a real value: a hole holed out from off the green.
      final body = const ScoreEdit(totalPutts: Patch(0)).toJson();

      expect(body, {'total_putts': 0});
    });

    test('serializes each grade to its wire value', () {
      final body = const ScoreEdit(
        enterZoneResult: Patch(ZoneResult.penalty),
        downInThreeResult: Patch(DownInThree.miss),
        shortPuttResult: Patch(ShortPutt.plus),
      ).toJson();

      expect(body, {
        'enter_zone_result': 'O',
        'down_in_three_result': 'X',
        'short_putt_result': 'PLUS',
      });
    });

    test('an edit that mentions nothing is empty', () {
      expect(const ScoreEdit().isEmpty, isTrue);
      expect(const ScoreEdit(totalStrokes: Patch<int>(null)).isEmpty, isFalse);
    });
  });
}
