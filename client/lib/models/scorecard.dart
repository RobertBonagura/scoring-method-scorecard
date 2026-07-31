/// Wire types for the scorecard API, mirrored by hand.
///
/// These are hand-written rather than generated, for the same reason the Go
/// handlers hand-write their response structs and the debug client hand-writes
/// `src/types.ts`: a change to the wire contract should be a deliberate edit in
/// every consumer, not something that silently regenerates.
library;

/// Thrown when the server sends a value this client does not know about, which
/// means the wire contract moved without this file being updated. The API layer
/// turns it into a failed result rather than letting it crash a screen.
class WireFormatException implements Exception {
  WireFormatException(this.message);

  final String message;

  @override
  String toString() => 'WireFormatException: $message';
}

T _byWire<T>(Iterable<T> values, String Function(T) wireOf, String raw, String field) {
  for (final v in values) {
    if (wireOf(v) == raw) return v;
  }
  throw WireFormatException('unknown $field "$raw"');
}

/// Did the player reach within 100 yards in regulation?
/// See docs/THE_SCORING_METHOD.md §2A.
enum ZoneResult {
  check('CHECK', '✓'),
  miss('X', '✗'),
  penalty('O', 'O');

  const ZoneResult(this.wire, this.label);

  final String wire;
  final String label;

  static ZoneResult parse(String raw) => _byWire(values, (v) => v.wire, raw, 'enter_zone_result');
}

/// Once inside the zone, holed out in three shots or fewer? §2B.
enum DownInThree {
  check('CHECK', '✓'),
  miss('X', '✗');

  const DownInThree(this.wire, this.label);

  final String wire;
  final String label;

  static DownInThree parse(String raw) => _byWire(values, (v) => v.wire, raw, 'down_in_three_result');
}

/// Putts from 4ft and under, where PLUS is the bonus for sinking a longer one. §2C.
enum ShortPutt {
  check('CHECK', '✓'),
  miss('X', '✗'),
  plus('PLUS', '+');

  const ShortPutt(this.wire, this.label);

  final String wire;
  final String label;

  static ShortPutt parse(String raw) => _byWire(values, (v) => v.wire, raw, 'short_putt_result');
}

enum ScorecardStatus {
  inProgress('IN_PROGRESS', 'In progress'),
  published('PUBLISHED', 'Published');

  const ScorecardStatus(this.wire, this.label);

  final String wire;
  final String label;

  static ScorecardStatus parse(String raw) => _byWire(values, (v) => v.wire, raw, 'status');
}

/// One hole's line on a card: the hole's own details plus the four grades, each
/// null until the player records it. Null is "not yet played", which is a
/// different thing from any of the graded outcomes — notably it is not an X.
class Score {
  const Score({
    required this.id,
    required this.holeId,
    required this.holeNumber,
    required this.par,
    required this.yards,
    this.enterZoneResult,
    this.downInThreeResult,
    this.shortPuttResult,
    this.totalPutts,
    this.totalStrokes,
  });

  final String id;
  final String holeId;
  final int holeNumber;
  final int par;
  final int yards;
  final ZoneResult? enterZoneResult;
  final DownInThree? downInThreeResult;
  final ShortPutt? shortPuttResult;
  final int? totalPutts;
  final int? totalStrokes;

  /// Mirrors the server's publish rule: a hole counts as recorded once it has
  /// all four grades. `totalStrokes` is deliberately not one of them — it is
  /// context for the player, not something The Scoring Method grades.
  bool get isRecorded =>
      enterZoneResult != null &&
      downInThreeResult != null &&
      shortPuttResult != null &&
      totalPutts != null;

  factory Score.fromJson(Map<String, dynamic> json) {
    final zone = json['enter_zone_result'] as String?;
    final down = json['down_in_three_result'] as String?;
    final putt = json['short_putt_result'] as String?;

    return Score(
      id: json['id'] as String,
      holeId: json['hole_id'] as String,
      holeNumber: json['hole_number'] as int,
      par: json['par'] as int,
      yards: json['yards'] as int,
      enterZoneResult: zone == null ? null : ZoneResult.parse(zone),
      downInThreeResult: down == null ? null : DownInThree.parse(down),
      shortPuttResult: putt == null ? null : ShortPutt.parse(putt),
      totalPutts: json['total_putts'] as int?,
      totalStrokes: json['total_strokes'] as int?,
    );
  }

  /// Used for the optimistic update on a grade tap: the UI shows the new value
  /// immediately, and the server's response replaces it once the PATCH lands.
  /// Every field is nullable, so each one takes an explicit "clear" flag rather
  /// than relying on null to mean "leave alone".
  Score copyWith({
    ZoneResult? enterZoneResult,
    bool clearEnterZoneResult = false,
    DownInThree? downInThreeResult,
    bool clearDownInThreeResult = false,
    ShortPutt? shortPuttResult,
    bool clearShortPuttResult = false,
    int? totalPutts,
    bool clearTotalPutts = false,
    int? totalStrokes,
    bool clearTotalStrokes = false,
  }) {
    return Score(
      id: id,
      holeId: holeId,
      holeNumber: holeNumber,
      par: par,
      yards: yards,
      enterZoneResult: clearEnterZoneResult ? null : (enterZoneResult ?? this.enterZoneResult),
      downInThreeResult: clearDownInThreeResult ? null : (downInThreeResult ?? this.downInThreeResult),
      shortPuttResult: clearShortPuttResult ? null : (shortPuttResult ?? this.shortPuttResult),
      totalPutts: clearTotalPutts ? null : (totalPutts ?? this.totalPutts),
      totalStrokes: clearTotalStrokes ? null : (totalStrokes ?? this.totalStrokes),
    );
  }
}

/// A scorecard and its 18 score rows, as returned by start_round, the card read
/// and publish.
class Scorecard {
  const Scorecard({
    required this.id,
    required this.courseId,
    required this.userId,
    required this.date,
    required this.status,
    required this.scores,
  });

  final String id;
  final String courseId;
  final String userId;

  /// Kept as the wire's plain YYYY-MM-DD string: it is only ever displayed, and
  /// parsing it to a DateTime would invite a timezone shift on the way back out.
  final String date;
  final ScorecardStatus status;
  final List<Score> scores;

  bool get isPublished => status == ScorecardStatus.published;

  int get holesRecorded => scores.where((s) => s.isRecorded).length;

  List<int> get missingHoleNumbers =>
      scores.where((s) => !s.isRecorded).map((s) => s.holeNumber).toList();

  factory Scorecard.fromJson(Map<String, dynamic> json) {
    final scores = (json['scores'] as List<dynamic>? ?? const [])
        .map((e) => Score.fromJson(e as Map<String, dynamic>))
        .toList()
      ..sort((a, b) => a.holeNumber.compareTo(b.holeNumber));

    return Scorecard(
      id: json['id'] as String,
      courseId: json['course_id'] as String,
      userId: json['user_id'] as String,
      date: json['date'] as String,
      status: ScorecardStatus.parse(json['status'] as String),
      scores: scores,
    );
  }

  Scorecard withScore(Score updated) {
    return Scorecard(
      id: id,
      courseId: courseId,
      userId: userId,
      date: date,
      status: status,
      scores: [
        for (final s in scores) if (s.id == updated.id) updated else s,
      ],
    );
  }
}

/// The list view's shape. It carries counts instead of the score rows, so
/// rendering the rounds list does not pull 900 rows nobody asked for.
class ScorecardSummary {
  const ScorecardSummary({
    required this.id,
    required this.courseId,
    required this.courseName,
    required this.userId,
    required this.date,
    required this.status,
    required this.holeCount,
    required this.holesRecorded,
  });

  final String id;
  final String courseId;
  final String courseName;
  final String userId;
  final String date;
  final ScorecardStatus status;
  final int holeCount;
  final int holesRecorded;

  factory ScorecardSummary.fromJson(Map<String, dynamic> json) {
    return ScorecardSummary(
      id: json['id'] as String,
      courseId: json['course_id'] as String,
      courseName: json['course_name'] as String,
      userId: json['user_id'] as String,
      date: json['date'] as String,
      status: ScorecardStatus.parse(json['status'] as String),
      holeCount: json['hole_count'] as int,
      holesRecorded: json['holes_recorded'] as int,
    );
  }
}

/// The single error envelope every non-2xx response uses.
///
/// `details` stays a raw map rather than being modelled per code, because the
/// two that matter carry different shapes: `scorecard_id` on round_in_progress
/// and `missing_holes` on incomplete_scorecard.
class ApiError {
  const ApiError({required this.code, required this.message, this.details});

  final String code;
  final String message;
  final Map<String, dynamic>? details;

  factory ApiError.fromJson(Map<String, dynamic> json) {
    final error = json['error'] as Map<String, dynamic>;
    return ApiError(
      code: error['code'] as String? ?? 'unknown',
      message: error['message'] as String? ?? 'unknown error',
      details: error['details'] as Map<String, dynamic>?,
    );
  }

  /// Set on a 409 round_in_progress, so the client can resume the open card
  /// rather than making the player work out what went wrong.
  String? get scorecardId => details?['scorecard_id'] as String?;

  /// Set on a 409 incomplete_scorecard: the hole numbers still unrecorded.
  List<int> get missingHoles {
    final raw = details?['missing_holes'];
    if (raw is! List) return const [];
    return raw.whereType<num>().map((n) => n.toInt()).toList();
  }
}
