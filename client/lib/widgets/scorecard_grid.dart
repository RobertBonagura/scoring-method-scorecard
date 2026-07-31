import 'package:flutter/material.dart';

import '../models/scorecard.dart';
import 'grade_selector.dart';

/// The card itself: holes across, the four graded categories down.
///
/// This is the artifact The Scoring Method is built around (docs/THE_SCORING_METHOD.md §2),
/// and reading a round as a grid is how the player sees a pattern — three O's
/// in a row off the tee, or a column of made zones with missed down-in-threes —
/// which a list of totals hides.
///
/// The label column sits outside the horizontal scroll view so it stays put
/// while the hole columns scroll on a narrow phone.
class ScorecardGrid extends StatelessWidget {
  const ScorecardGrid({super.key, required this.scores, this.onSelectHole});

  final List<Score> scores;

  /// Tapping a hole column jumps to that hole. Null on a published card, where
  /// there is nothing to go back and edit.
  final ValueChanged<int>? onSelectHole;

  @override
  Widget build(BuildContext context) {
    final front = scores.take(9).toList();
    final back = scores.skip(9).toList();

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _NineTable(title: 'Out', scores: front, onSelectHole: onSelectHole),
        if (back.isNotEmpty) ...[
          const SizedBox(height: 20),
          _NineTable(title: 'In', scores: back, onSelectHole: onSelectHole),
        ],
      ],
    );
  }
}

class _NineTable extends StatelessWidget {
  const _NineTable({
    required this.title,
    required this.scores,
    required this.onSelectHole,
  });

  static const _labelWidth = 66.0;
  static const _holeWidth = 34.0;
  static const _totalWidth = 42.0;
  static const _rowHeight = 30.0;

  final String title;
  final List<Score> scores;
  final ValueChanged<int>? onSelectHole;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    final rows = <_GridRow>[
      _GridRow(
        label: 'Hole',
        header: true,
        cellOf: (s) => _Cell('${s.holeNumber}'),
        total: title,
      ),
      _GridRow(
        label: 'Par',
        cellOf: (s) => _Cell('${s.par}'),
        total: '${scores.fold<int>(0, (n, s) => n + s.par)}',
      ),
      _GridRow(
        label: 'Zone',
        cellOf: (s) => _Cell(s.enterZoneResult?.label, mark: true),
        total: '${_count(scores, (s) => s.enterZoneResult == ZoneResult.check)}',
      ),
      _GridRow(
        label: 'Down in 3',
        cellOf: (s) => _Cell(s.downInThreeResult?.label, mark: true),
        total: '${_count(scores, (s) => s.downInThreeResult == DownInThree.check)}',
      ),
      _GridRow(
        label: '4ft putt',
        cellOf: (s) => _Cell(s.shortPuttResult?.label, mark: true),
        total: '${_count(scores, (s) => s.shortPuttResult != ShortPutt.miss && s.shortPuttResult != null)}',
      ),
      _GridRow(
        label: 'Putts',
        cellOf: (s) => _Cell(s.totalPutts?.toString()),
        total: '${scores.fold<int>(0, (n, s) => n + (s.totalPutts ?? 0))}',
      ),
      _GridRow(
        label: 'Strokes',
        cellOf: (s) => _Cell(s.totalStrokes?.toString()),
        total: '${scores.fold<int>(0, (n, s) => n + (s.totalStrokes ?? 0))}',
      ),
    ];

    return DecoratedBox(
      decoration: BoxDecoration(
        border: Border.all(color: theme.dividerColor),
        borderRadius: BorderRadius.circular(12),
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(12),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SizedBox(
              width: _labelWidth,
              child: Column(
                children: [
                  for (final row in rows)
                    Container(
                      height: _rowHeight,
                      alignment: Alignment.centerLeft,
                      padding: const EdgeInsets.only(left: 10),
                      color: row.header
                          ? scheme.surfaceContainerHighest
                          : Colors.transparent,
                      child: Text(
                        row.label,
                        style: theme.textTheme.labelSmall?.copyWith(
                          fontWeight: row.header ? FontWeight.w700 : FontWeight.w500,
                        ),
                      ),
                    ),
                ],
              ),
            ),
            VerticalDivider(width: 1, color: theme.dividerColor),
            Expanded(
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    for (final score in scores)
                      _HoleColumn(
                        width: _holeWidth,
                        rowHeight: _rowHeight,
                        rows: rows,
                        score: score,
                        onTap: onSelectHole == null
                            ? null
                            : () => onSelectHole!(score.holeNumber),
                      ),
                    SizedBox(
                      width: _totalWidth,
                      child: Column(
                        children: [
                          for (final row in rows)
                            Container(
                              height: _rowHeight,
                              alignment: Alignment.center,
                              color: scheme.surfaceContainerHighest,
                              child: Text(
                                row.total,
                                style: theme.textTheme.labelMedium
                                    ?.copyWith(fontWeight: FontWeight.w700),
                              ),
                            ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  static int _count(List<Score> scores, bool Function(Score) test) =>
      scores.where(test).length;
}

class _HoleColumn extends StatelessWidget {
  const _HoleColumn({
    required this.width,
    required this.rowHeight,
    required this.rows,
    required this.score,
    required this.onTap,
  });

  final double width;
  final double rowHeight;
  final List<_GridRow> rows;
  final Score score;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);

    return InkWell(
      onTap: onTap,
      child: SizedBox(
        width: width,
        child: Column(
          children: [
            for (final row in rows)
              Container(
                height: rowHeight,
                alignment: Alignment.center,
                color: row.header
                    ? theme.colorScheme.surfaceContainerHighest
                    : Colors.transparent,
                child: row.cellOf(score).build(context, header: row.header),
              ),
          ],
        ),
      ),
    );
  }
}

class _GridRow {
  const _GridRow({
    required this.label,
    required this.cellOf,
    required this.total,
    this.header = false,
  });

  final String label;
  final _Cell Function(Score) cellOf;
  final String total;
  final bool header;
}

/// One square of the card. A null value prints a dot rather than a blank, so an
/// unplayed hole reads as "nothing recorded" instead of as an oversight.
class _Cell {
  const _Cell(this.value, {this.mark = false});

  final String? value;

  /// Grade symbols get the meaning colour; raw counts stay in the text colour.
  final bool mark;

  Widget build(BuildContext context, {required bool header}) {
    final theme = Theme.of(context);
    final text = value;

    if (text == null) {
      return Text('·', style: TextStyle(color: theme.hintColor, fontSize: 16));
    }

    return Text(
      text,
      style: TextStyle(
        fontSize: mark ? 17 : 14,
        fontWeight: mark || header ? FontWeight.w700 : FontWeight.w500,
        color: mark
            ? markColor(text, theme.colorScheme)
            : theme.colorScheme.onSurface,
      ),
    );
  }
}
