import 'package:flutter/material.dart';

import '../models/scorecard.dart';

/// How far along a hole is, which is what the strip and the grid colour by.
enum HoleProgress { empty, partial, complete }

HoleProgress progressOf(Score score) {
  if (score.isRecorded) return HoleProgress.complete;

  final started = score.enterZoneResult != null ||
      score.downInThreeResult != null ||
      score.shortPuttResult != null ||
      score.totalPutts != null ||
      score.totalStrokes != null;

  return started ? HoleProgress.partial : HoleProgress.empty;
}

/// The row of 18 holes pinned under the hole entry screen.
///
/// It does two jobs at once: it is the only always-visible view of how the
/// round is going, and it replaces blind swiping — the player can jump straight
/// to the hole they need to fix instead of paging through the ones in between.
class HoleStrip extends StatefulWidget {
  const HoleStrip({
    super.key,
    required this.scores,
    required this.currentIndex,
    required this.onSelect,
  });

  final List<Score> scores;
  final int currentIndex;
  final ValueChanged<int> onSelect;

  @override
  State<HoleStrip> createState() => _HoleStripState();
}

class _HoleStripState extends State<HoleStrip> {
  static const _cellWidth = 44.0;
  static const _gap = 6.0;

  final _controller = ScrollController();

  @override
  void didUpdateWidget(HoleStrip old) {
    super.didUpdateWidget(old);
    if (old.currentIndex != widget.currentIndex) _revealCurrent();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  /// Keeps the hole being played inside the viewport as the player swipes, so
  /// the strip never shows a window that excludes where they are.
  void _revealCurrent() {
    if (!_controller.hasClients) return;

    final position = widget.currentIndex * (_cellWidth + _gap);
    final viewport = _controller.position.viewportDimension;
    final target = (position - viewport / 2 + _cellWidth / 2)
        .clamp(0.0, _controller.position.maxScrollExtent);

    _controller.animateTo(
      target,
      duration: const Duration(milliseconds: 200),
      curve: Curves.easeOut,
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);

    return Container(
      height: 60,
      decoration: BoxDecoration(
        color: theme.colorScheme.surface,
        border: Border(top: BorderSide(color: theme.dividerColor)),
      ),
      child: ListView.separated(
        controller: _controller,
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        itemCount: widget.scores.length,
        separatorBuilder: (_, _) => const SizedBox(width: _gap),
        itemBuilder: (context, index) => SizedBox(
          width: _cellWidth,
          child: _HoleCell(
            score: widget.scores[index],
            current: index == widget.currentIndex,
            onTap: () => widget.onSelect(index),
          ),
        ),
      ),
    );
  }
}

class _HoleCell extends StatelessWidget {
  const _HoleCell({
    required this.score,
    required this.current,
    required this.onTap,
  });

  final Score score;
  final bool current;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final progress = progressOf(score);

    final (background, foreground) = switch (progress) {
      HoleProgress.complete => (const Color(0xFF2E7D32), Colors.white),
      HoleProgress.partial => (const Color(0xFFFFE082), const Color(0xFF5D4037)),
      HoleProgress.empty => (scheme.surfaceContainerHighest, scheme.onSurfaceVariant),
    };

    return Semantics(
      selected: current,
      label: 'Hole ${score.holeNumber}, ${switch (progress) {
        HoleProgress.complete => 'recorded',
        HoleProgress.partial => 'partly recorded',
        HoleProgress.empty => 'not recorded',
      }}',
      child: Material(
        color: background,
        borderRadius: BorderRadius.circular(10),
        child: InkWell(
          borderRadius: BorderRadius.circular(10),
          onTap: onTap,
          child: Container(
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(10),
              border: current
                  ? Border.all(color: scheme.onSurface, width: 2.5)
                  : null,
            ),
            child: Center(
              child: Text(
                '${score.holeNumber}',
                style: TextStyle(
                  fontSize: 15,
                  fontWeight: current ? FontWeight.w800 : FontWeight.w600,
                  color: foreground,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
