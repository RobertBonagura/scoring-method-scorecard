import 'package:flutter/foundation.dart';

import '../api/client.dart';
import '../models/scorecard.dart';

/// Holds the round currently being played and pushes each grade to the server.
///
/// One ChangeNotifier is enough state management here: there is exactly one
/// active round on screen at a time, and every screen that cares about it is
/// below the same provider.
class RoundStore extends ChangeNotifier {
  RoundStore(this._api, Scorecard card) : _card = card;

  final ScorecardApi _api;

  Scorecard _card;
  Scorecard get card => _card;

  /// The most recent write failure, cleared once the UI has shown it. The write
  /// has already been rolled back by the time this is set.
  String? _lastError;
  String? get lastError => _lastError;

  bool _publishing = false;
  bool get publishing => _publishing;

  void clearError() {
    _lastError = null;
  }

  Score scoreAt(int index) => _card.scores[index];

  /// Applies a grade change optimistically, then persists it.
  ///
  /// The local state moves first so a tap is instant — this screen is used
  /// one-handed on a golf course, and waiting on a round trip per tap would
  /// make it feel broken. If the PATCH fails the previous card is restored and
  /// [lastError] is set, so the UI never keeps a value the server rejected.
  ///
  /// This is also the shape an offline queue drops into later: the local write
  /// already happens first, so queueing means not awaiting the network here.
  Future<void> applyEdit(Score score, ScoreEdit edit, Score optimistic) async {
    if (edit.isEmpty) return;

    final previous = _card;
    _card = _card.withScore(optimistic);
    notifyListeners();

    final result = await _api.patchScore(
      scorecardId: _card.id,
      scoreId: score.id,
      edit: edit,
    );

    if (result.ok && result.data != null) {
      // Trust the server's version over the optimistic one.
      _card = _card.withScore(result.data!);
    } else {
      _card = previous;
      _lastError = result.transportError ?? result.error?.message ?? 'could not save';
    }
    notifyListeners();
  }

  /// Closes the round out. Returns the error on failure so the caller can react
  /// to incomplete_scorecard by sending the player back to the missing holes.
  Future<ApiError?> publish() async {
    _publishing = true;
    notifyListeners();

    final result = await _api.publish(_card.id);

    _publishing = false;
    if (result.ok && result.data != null) {
      _card = result.data!;
      notifyListeners();
      return null;
    }

    _lastError = result.transportError;
    notifyListeners();
    return result.error;
  }

  Future<void> refresh() async {
    final result = await _api.getScorecard(_card.id);
    if (result.ok && result.data != null) {
      _card = result.data!;
      notifyListeners();
    }
  }
}
