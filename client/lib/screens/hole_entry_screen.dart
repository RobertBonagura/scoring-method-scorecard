import 'package:flutter/material.dart';

import '../api/client.dart';
import '../models/scorecard.dart';
import '../state/round_store.dart';
import '../widgets/grade_selector.dart';
import '../widgets/hole_strip.dart';
import 'summary_screen.dart';

/// The core screen: one hole per page, swiped through as the player walks.
///
/// Hole-by-hole is the actual usage pattern — grades get entered on the green,
/// not reconstructed afterwards — so each page holds everything for one hole and
/// nothing else, sized to fit without scrolling.
class HoleEntryScreen extends StatefulWidget {
  const HoleEntryScreen({super.key, required this.store});

  final RoundStore store;

  @override
  State<HoleEntryScreen> createState() => _HoleEntryScreenState();
}

class _HoleEntryScreenState extends State<HoleEntryScreen> {
  final _pages = PageController();
  int _current = 0;

  @override
  void initState() {
    super.initState();
    widget.store.addListener(_onStoreChanged);
  }

  @override
  void dispose() {
    widget.store.removeListener(_onStoreChanged);
    _pages.dispose();
    super.dispose();
  }

  /// A failed write has already been rolled back by the store; this is what
  /// tells the player it did not stick, so the UI never quietly disagrees with
  /// the server.
  void _onStoreChanged() {
    final error = widget.store.lastError;
    if (error == null || !mounted) return;

    widget.store.clearError();
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(
        SnackBar(
          content: Text('Not saved: $error'),
          backgroundColor: Theme.of(context).colorScheme.error,
        ),
      );
  }

  void _goToIndex(int index) {
    if (!_pages.hasClients) return;
    _pages.animateToPage(
      index,
      duration: const Duration(milliseconds: 250),
      curve: Curves.easeOut,
    );
  }

  /// The card view pops with a hole number when the player taps a hole in the
  /// grid, which is how they get back to one they need to fix.
  Future<void> _openCard() async {
    final goTo = await Navigator.of(context).push<int>(
      MaterialPageRoute(builder: (_) => SummaryScreen(store: widget.store)),
    );
    if (goTo == null || !mounted) return;

    final index =
        widget.store.card.scores.indexWhere((s) => s.holeNumber == goTo);
    if (index >= 0) _goToIndex(index);
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.store,
      builder: (context, _) {
        final scores = widget.store.card.scores;
        final recorded = widget.store.card.holesRecorded;
        final total = scores.length;

        return Scaffold(
          appBar: AppBar(
            title: Text('Hole ${scores[_current].holeNumber}'),
            bottom: PreferredSize(
              preferredSize: const Size.fromHeight(4),
              child: LinearProgressIndicator(
                value: total == 0 ? 0 : recorded / total,
              ),
            ),
            actions: [
              TextButton.icon(
                onPressed: _openCard,
                icon: const Icon(Icons.grid_on),
                label: Text('$recorded/$total'),
              ),
            ],
          ),
          body: Column(
            children: [
              Expanded(
                child: PageView.builder(
                  controller: _pages,
                  itemCount: total,
                  onPageChanged: (index) => setState(() => _current = index),
                  itemBuilder: (context, index) => _HolePage(
                    store: widget.store,
                    score: scores[index],
                  ),
                ),
              ),
              // Pinned rather than scrolled past: it is the only always-visible
              // view of the round, and the way to move between holes.
              HoleStrip(
                scores: scores,
                currentIndex: _current,
                onSelect: _goToIndex,
              ),
            ],
          ),
        );
      },
    );
  }
}

/// One hole, filling the screen exactly once.
///
/// The five controls divide whatever height is left after the header, so the
/// tap targets grow on a larger phone instead of leaving dead space — and
/// nothing needs scrolling to reach, because a control that has to be scrolled
/// to is a control that gets skipped between shots.
class _HolePage extends StatelessWidget {
  const _HolePage({required this.store, required this.score});

  /// A hole is rarely over five putts or a dozen strokes, so the numbers are
  /// offered directly: one tap instead of one per increment.
  static const _puttOptions = [0, 1, 2, 3, 4, 5];
  static const _strokeOptions = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12];

  final RoundStore store;
  final Score score;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final toZone = score.par - 2;

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 10, 16, 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Chip(label: Text('Par ${score.par}'), visualDensity: VisualDensity.compact),
              const SizedBox(width: 8),
              Chip(label: Text('${score.yards} yds'), visualDensity: VisualDensity.compact),
              const Spacer(),
              // The strip already turns green; this just says why, in place.
              if (score.isRecorded)
                Icon(Icons.check_circle, color: theme.colorScheme.primary),
            ],
          ),
          const SizedBox(height: 2),
          Text(
            // The zone is entered in par - 2 strokes: 1 on a par 3, 2 on a par
            // 4, 3 on a par 5. Showing it saves the player doing the arithmetic.
            'Reach the scoring zone (100 yds) in $toZone '
            '${toZone == 1 ? 'shot' : 'shots'}',
            style: theme.textTheme.bodySmall?.copyWith(color: theme.hintColor),
          ),
          const SizedBox(height: 10),
          Expanded(
            child: Column(
              children: [
                Expanded(
                  child: GradeRow<ZoneResult>(
                    label: 'Enter scoring zone',
                    options: ZoneResult.values,
                    labelOf: (v) => v.label,
                    selected: score.enterZoneResult,
                    onChanged: (value) => store.applyEdit(
                      score,
                      ScoreEdit(enterZoneResult: Patch(value)),
                      score.copyWith(
                        enterZoneResult: value,
                        clearEnterZoneResult: value == null,
                      ),
                    ),
                  ),
                ),
                const SizedBox(height: 12),
                Expanded(
                  child: GradeRow<DownInThree>(
                    label: 'Down in 3',
                    options: DownInThree.values,
                    labelOf: (v) => v.label,
                    selected: score.downInThreeResult,
                    onChanged: (value) => store.applyEdit(
                      score,
                      ScoreEdit(downInThreeResult: Patch(value)),
                      score.copyWith(
                        downInThreeResult: value,
                        clearDownInThreeResult: value == null,
                      ),
                    ),
                  ),
                ),
                const SizedBox(height: 12),
                Expanded(
                  child: GradeRow<ShortPutt>(
                    label: 'Putts 4ft & under',
                    options: ShortPutt.values,
                    labelOf: (v) => v.label,
                    selected: score.shortPuttResult,
                    onChanged: (value) => store.applyEdit(
                      score,
                      ScoreEdit(shortPuttResult: Patch(value)),
                      score.copyWith(
                        shortPuttResult: value,
                        clearShortPuttResult: value == null,
                      ),
                    ),
                  ),
                ),
                const SizedBox(height: 12),
                Expanded(
                  child: NumberRow(
                    label: 'Total putts',
                    values: _puttOptions,
                    selected: score.totalPutts,
                    onChanged: (value) => store.applyEdit(
                      score,
                      ScoreEdit(totalPutts: Patch(value)),
                      score.copyWith(
                        totalPutts: value,
                        clearTotalPutts: value == null,
                      ),
                    ),
                  ),
                ),
                const SizedBox(height: 12),
                Expanded(
                  child: NumberRow(
                    label: 'Total strokes (optional)',
                    values: _strokeOptions,
                    selected: score.totalStrokes,
                    // Too wide a range to divide the screen by, so it scrolls.
                    scrollable: true,
                    onChanged: (value) => store.applyEdit(
                      score,
                      ScoreEdit(totalStrokes: Patch(value)),
                      score.copyWith(
                        totalStrokes: value,
                        clearTotalStrokes: value == null,
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
