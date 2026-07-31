import 'package:flutter/material.dart';

import '../api/client.dart';
import '../models/scorecard.dart';
import '../state/round_store.dart';
import '../widgets/grade_selector.dart';
import 'summary_screen.dart';

/// The core screen: one hole per page, swiped through as the player walks.
///
/// Hole-by-hole is the actual usage pattern — grades get entered on the green,
/// not reconstructed afterwards — so each page holds everything for one hole and
/// nothing else.
class HoleEntryScreen extends StatefulWidget {
  const HoleEntryScreen({super.key, required this.store, this.initialHole});

  final RoundStore store;

  /// Hole number to open on, used when the summary sends the player back to an
  /// unrecorded hole.
  final int? initialHole;

  @override
  State<HoleEntryScreen> createState() => _HoleEntryScreenState();
}

class _HoleEntryScreenState extends State<HoleEntryScreen> {
  late final PageController _pages;
  late int _current;

  @override
  void initState() {
    super.initState();
    _current = _indexOfHole(widget.initialHole) ?? 0;
    _pages = PageController(initialPage: _current);
    widget.store.addListener(_onStoreChanged);
  }

  @override
  void dispose() {
    widget.store.removeListener(_onStoreChanged);
    _pages.dispose();
    super.dispose();
  }

  int? _indexOfHole(int? holeNumber) {
    if (holeNumber == null) return null;
    final index =
        widget.store.card.scores.indexWhere((s) => s.holeNumber == holeNumber);
    return index < 0 ? null : index;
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

  void _openSummary() {
    Navigator.of(context).push<void>(
      MaterialPageRoute(builder: (_) => SummaryScreen(store: widget.store)),
    );
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.store,
      builder: (context, _) {
        final card = widget.store.card;
        final recorded = card.holesRecorded;
        final total = card.scores.length;

        return Scaffold(
          appBar: AppBar(
            title: Text('Hole ${card.scores[_current].holeNumber}'),
            bottom: PreferredSize(
              preferredSize: const Size.fromHeight(4),
              child: LinearProgressIndicator(
                value: total == 0 ? 0 : recorded / total,
              ),
            ),
            actions: [
              TextButton.icon(
                onPressed: _openSummary,
                icon: const Icon(Icons.flag),
                label: Text('$recorded/$total'),
              ),
            ],
          ),
          body: PageView.builder(
            controller: _pages,
            itemCount: card.scores.length,
            onPageChanged: (index) => setState(() => _current = index),
            itemBuilder: (context, index) => _HolePage(
              store: widget.store,
              score: card.scores[index],
            ),
          ),
        );
      },
    );
  }
}

class _HolePage extends StatelessWidget {
  const _HolePage({required this.store, required this.score});

  final RoundStore store;
  final Score score;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);

    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(20, 12, 20, 40),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Text('Hole ${score.holeNumber}', style: theme.textTheme.headlineMedium),
              const Spacer(),
              Chip(label: Text('Par ${score.par}')),
              const SizedBox(width: 8),
              Chip(label: Text('${score.yards} yds')),
            ],
          ),
          const SizedBox(height: 4),
          Text(
            // The zone is entered in par - 2 strokes: 1 on a par 3, 2 on a par
            // 4, 3 on a par 5. Showing it saves the player doing the arithmetic.
            'Enter the scoring zone (100 yds) in ${score.par - 2} '
            '${score.par - 2 == 1 ? 'shot' : 'shots'}',
            style: theme.textTheme.bodyMedium?.copyWith(color: theme.hintColor),
          ),
          const SizedBox(height: 24),
          GradeSelector<ZoneResult>(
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
          const SizedBox(height: 24),
          GradeSelector<DownInThree>(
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
          const SizedBox(height: 24),
          GradeSelector<ShortPutt>(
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
          const SizedBox(height: 24),
          CountStepper(
            label: 'Total putts',
            value: score.totalPutts,
            onChanged: (value) => store.applyEdit(
              score,
              ScoreEdit(totalPutts: Patch(value)),
              score.copyWith(totalPutts: value, clearTotalPutts: value == null),
            ),
          ),
          const SizedBox(height: 24),
          CountStepper(
            label: 'Total strokes (optional)',
            value: score.totalStrokes,
            minimum: 1,
            onChanged: (value) => store.applyEdit(
              score,
              ScoreEdit(totalStrokes: Patch(value)),
              score.copyWith(totalStrokes: value, clearTotalStrokes: value == null),
            ),
          ),
          const SizedBox(height: 24),
          if (score.isRecorded)
            Row(
              children: [
                Icon(Icons.check_circle, color: theme.colorScheme.primary),
                const SizedBox(width: 8),
                const Text('Hole recorded'),
              ],
            )
          else
            Text(
              'All four grades are needed before the round can be published.',
              style: theme.textTheme.bodySmall?.copyWith(color: theme.hintColor),
            ),
        ],
      ),
    );
  }
}
