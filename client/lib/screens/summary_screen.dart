import 'package:flutter/material.dart';

import '../models/scorecard.dart';
import '../state/round_store.dart';
import 'hole_entry_screen.dart';

/// End-of-round tallies and the publish action.
///
/// The tallies are counted locally rather than fetched: every number here is
/// derivable from the card already on screen, and this is not the FR2
/// assessment — no diagnosis or practice plan, just the raw counts from
/// docs/THE_SCORING_METHOD.md §2.
class SummaryScreen extends StatelessWidget {
  const SummaryScreen({super.key, required this.store});

  final RoundStore store;

  Future<void> _publish(BuildContext context) async {
    final error = await store.publish();
    if (!context.mounted) return;

    if (error == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('Round published')),
      );
      return;
    }

    // The server lists exactly which holes are still unrecorded, so this can
    // send the player back to one instead of making them hunt for it.
    if (error.code == 'incomplete_scorecard') {
      final missing = error.missingHoles;
      await _showMissingHoles(context, missing);
      return;
    }

    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(error.message)),
    );
  }

  Future<void> _showMissingHoles(BuildContext context, List<int> missing) async {
    final goTo = await showDialog<int>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Round not finished'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('These holes still need all four grades:'),
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              children: [
                for (final hole in missing)
                  ActionChip(
                    label: Text('$hole'),
                    onPressed: () => Navigator.pop(context, hole),
                  ),
              ],
            ),
          ],
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: const Text('Close'),
          ),
        ],
      ),
    );

    if (goTo != null && context.mounted) {
      Navigator.of(context).pushReplacement(
        MaterialPageRoute(
          builder: (_) => HoleEntryScreen(store: store, initialHole: goTo),
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: store,
      builder: (context, _) {
        final card = store.card;
        final scores = card.scores;

        final zoneEntered =
            scores.where((s) => s.enterZoneResult == ZoneResult.check).length;
        final penalties =
            scores.where((s) => s.enterZoneResult == ZoneResult.penalty).length;
        final downInThree =
            scores.where((s) => s.downInThreeResult == DownInThree.check).length;
        final shortPuttsMissed =
            scores.where((s) => s.shortPuttResult == ShortPutt.miss).length;
        final bonusPutts =
            scores.where((s) => s.shortPuttResult == ShortPutt.plus).length;
        final totalPutts = scores.fold<int>(0, (sum, s) => sum + (s.totalPutts ?? 0));

        return Scaffold(
          appBar: AppBar(title: const Text('Round summary')),
          body: ListView(
            padding: const EdgeInsets.all(20),
            children: [
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Row(
                    children: [
                      Icon(card.isPublished ? Icons.lock : Icons.edit_note),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Text(
                          card.isPublished
                              ? 'Published ${card.date} — this card can no longer be edited.'
                              : '${card.holesRecorded} of ${scores.length} holes recorded.',
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 16),
              _Tally(
                label: 'Entered scoring zone',
                value: '$zoneEntered / ${scores.length}',
              ),
              _Tally(
                label: 'Down in 3',
                value: '$downInThree / ${scores.length}',
              ),
              _Tally(label: 'Penalties (O)', value: '$penalties'),
              _Tally(label: 'Short putts missed', value: '$shortPuttsMissed'),
              _Tally(label: 'Long putts made (+)', value: '$bonusPutts'),
              _Tally(label: 'Total putts', value: '$totalPutts'),
              const SizedBox(height: 24),
              if (!card.isPublished)
                FilledButton.icon(
                  onPressed: store.publishing ? null : () => _publish(context),
                  icon: store.publishing
                      ? const SizedBox(
                          width: 18,
                          height: 18,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.flag),
                  label: const Text('Publish round'),
                ),
              if (!card.isPublished) ...[
                const SizedBox(height: 8),
                Text(
                  'Publishing closes the round out and frees you to start the next one.',
                  style: Theme.of(context).textTheme.bodySmall,
                ),
              ],
            ],
          ),
        );
      },
    );
  }
}

class _Tally extends StatelessWidget {
  const _Tally({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 10),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Text(label, style: Theme.of(context).textTheme.bodyLarge),
          Text(value, style: Theme.of(context).textTheme.titleMedium),
        ],
      ),
    );
  }
}
