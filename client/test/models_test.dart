import 'package:flutter_test/flutter_test.dart';
import 'package:scorecard_client/models/scorecard.dart';

Map<String, dynamic> scoreJson({
  int holeNumber = 1,
  String? zone,
  String? down,
  String? putt,
  int? totalPutts,
}) {
  return {
    'id': 'score-$holeNumber',
    'hole_id': 'hole-$holeNumber',
    'hole_number': holeNumber,
    'par': 4,
    'yards': 412,
    'enter_zone_result': zone,
    'down_in_three_result': down,
    'short_putt_result': putt,
    'total_putts': totalPutts,
    'total_strokes': null,
  };
}

void main() {
  group('Score.isRecorded', () {
    test('needs all four grades', () {
      final partial = Score.fromJson(
        scoreJson(zone: 'CHECK', down: 'CHECK', putt: 'CHECK'),
      );
      expect(partial.isRecorded, isFalse, reason: 'total_putts is missing');

      final full = Score.fromJson(
        scoreJson(zone: 'CHECK', down: 'CHECK', putt: 'CHECK', totalPutts: 2),
      );
      expect(full.isRecorded, isTrue);
    });

    test('total_strokes is not required', () {
      // Mirrors the server's publish rule: strokes are context for the player,
      // not one of the four things The Scoring Method grades.
      final score = Score.fromJson(
        scoreJson(zone: 'X', down: 'X', putt: 'X', totalPutts: 3),
      );

      expect(score.totalStrokes, isNull);
      expect(score.isRecorded, isTrue);
    });

    test('a null grade is not the same as an X', () {
      final blank = Score.fromJson(scoreJson());
      expect(blank.enterZoneResult, isNull);
      expect(blank.isRecorded, isFalse);
    });
  });

  group('Scorecard', () {
    Map<String, dynamic> cardJson(List<Map<String, dynamic>> scores) => {
          'id': 'card-1',
          'course_id': 'course-1',
          'user_id': 'user-1',
          'date': '2026-07-30',
          'status': 'IN_PROGRESS',
          'scores': scores,
        };

    test('sorts scores by hole number regardless of response order', () {
      final card = Scorecard.fromJson(
        cardJson([scoreJson(holeNumber: 3), scoreJson(holeNumber: 1)]),
      );

      expect(card.scores.map((s) => s.holeNumber), [1, 3]);
    });

    test('reports the holes still missing grades', () {
      final card = Scorecard.fromJson(cardJson([
        scoreJson(holeNumber: 1, zone: 'CHECK', down: 'CHECK', putt: 'CHECK', totalPutts: 2),
        scoreJson(holeNumber: 2),
      ]));

      expect(card.holesRecorded, 1);
      expect(card.missingHoleNumbers, [2]);
    });

    test('withScore replaces only the matching hole', () {
      final card = Scorecard.fromJson(
        cardJson([scoreJson(holeNumber: 1), scoreJson(holeNumber: 2)]),
      );

      final updated = card.scores.first.copyWith(enterZoneResult: ZoneResult.check);
      final next = card.withScore(updated);

      expect(next.scores[0].enterZoneResult, ZoneResult.check);
      expect(next.scores[1].enterZoneResult, isNull);
    });
  });

  group('Score.copyWith', () {
    test('clears a grade only when explicitly asked', () {
      final graded = Score.fromJson(scoreJson(zone: 'CHECK', totalPutts: 2));

      // Passing nothing must not wipe the existing grade.
      expect(graded.copyWith().enterZoneResult, ZoneResult.check);
      expect(
        graded.copyWith(clearEnterZoneResult: true).enterZoneResult,
        isNull,
      );
      // Clearing one field leaves the others alone.
      expect(graded.copyWith(clearEnterZoneResult: true).totalPutts, 2);
    });
  });

  group('ApiError', () {
    test('exposes the open card id from round_in_progress', () {
      final error = ApiError.fromJson({
        'error': {
          'code': 'round_in_progress',
          'message': 'user already has a round in progress',
          'details': {'scorecard_id': 'card-9'},
        }
      });

      expect(error.scorecardId, 'card-9');
      expect(error.missingHoles, isEmpty);
    });

    test('exposes missing holes from incomplete_scorecard', () {
      final error = ApiError.fromJson({
        'error': {
          'code': 'incomplete_scorecard',
          'message': 'every hole must be recorded before publishing',
          'details': {'missing_holes': [4, 7, 18]},
        }
      });

      expect(error.missingHoles, [4, 7, 18]);
      expect(error.scorecardId, isNull);
    });

    test('tolerates an envelope with no details', () {
      final error = ApiError.fromJson({
        'error': {'code': 'scorecard_not_found', 'message': 'scorecard not found'}
      });

      expect(error.code, 'scorecard_not_found');
      expect(error.missingHoles, isEmpty);
      expect(error.scorecardId, isNull);
    });
  });

  group('wire enums', () {
    test('parse known values', () {
      expect(ZoneResult.parse('O'), ZoneResult.penalty);
      expect(DownInThree.parse('CHECK'), DownInThree.check);
      expect(ShortPutt.parse('PLUS'), ShortPutt.plus);
      expect(ScorecardStatus.parse('PUBLISHED'), ScorecardStatus.published);
    });

    test('reject a value this build does not know', () {
      // A server sending something new means the app is older than the API.
      // Failing loudly beats rendering it as "not recorded".
      expect(() => ZoneResult.parse('SOMETHING_NEW'), throwsA(isA<WireFormatException>()));
    });
  });
}
