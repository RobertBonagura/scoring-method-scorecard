import 'package:flutter/material.dart';

/// Colour by meaning: ✓ good, ✗ dropped shot, O penalty, + bonus.
///
/// The symbol is always on the button as well, so colour is never the only
/// signal — that matters both in direct sun and for a colourblind player.
Color markColor(String symbol, ColorScheme scheme) => switch (symbol) {
      '✓' => const Color(0xFF2E7D32),
      '✗' => scheme.error,
      'O' => const Color(0xFFE65100),
      '+' => const Color(0xFF1565C0),
      _ => scheme.primary,
    };

/// One graded category on a hole: a label and the mutually exclusive options,
/// laid out as a full-width row of symbol buttons.
///
/// Tapping the already-selected option clears it back to "not recorded" rather
/// than doing nothing. That is the only way to undo a mis-tap, and it is the one
/// UI path that exercises the API's explicit-null contract — sending null for a
/// grade is different from omitting it, and clearing is what sends the null.
///
/// Every control on the hole screen works this way, including the number rows,
/// so there is one interaction to learn: tap to set, tap again to clear.
class GradeRow<T> extends StatelessWidget {
  const GradeRow({
    super.key,
    required this.label,
    required this.options,
    required this.labelOf,
    required this.selected,
    required this.onChanged,
  });

  final String label;
  final List<T> options;
  final String Function(T) labelOf;
  final T? selected;

  /// Called with the tapped option, or null when the tap cleared the selection.
  final ValueChanged<T?> onChanged;

  @override
  Widget build(BuildContext context) {
    return _LabelledRow(
      label: label,
      child: Row(
        children: [
          for (final option in options)
            Expanded(
              child: Padding(
                padding: EdgeInsets.only(
                  right: option == options.last ? 0 : 8,
                ),
                child: _MarkButton(
                  symbol: labelOf(option),
                  selected: option == selected,
                  onTap: () => onChanged(option == selected ? null : option),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

/// A count recorded with one tap instead of a stepper.
///
/// Putts and strokes per hole live in a small known range, so offering the
/// numbers directly costs one tap where a stepper cost one per increment — and
/// it keeps the tap-again-to-clear behaviour the grades use.
///
/// [scrollable] lays the numbers out at a fixed width and scrolls sideways,
/// which is what strokes need: their range is too wide to divide the screen by.
class NumberRow extends StatelessWidget {
  const NumberRow({
    super.key,
    required this.label,
    required this.values,
    required this.selected,
    required this.onChanged,
    this.scrollable = false,
  });

  final String label;
  final List<int> values;
  final int? selected;

  /// Called with the tapped number, or null when the tap cleared it.
  final ValueChanged<int?> onChanged;
  final bool scrollable;

  @override
  Widget build(BuildContext context) {
    Widget buttonFor(int value) => _MarkButton(
          symbol: '$value',
          selected: value == selected,
          onTap: () => onChanged(value == selected ? null : value),
          neutral: true,
        );

    return _LabelledRow(
      label: label,
      child: scrollable
          ? ListView.separated(
              scrollDirection: Axis.horizontal,
              itemCount: values.length,
              separatorBuilder: (_, _) => const SizedBox(width: 8),
              itemBuilder: (context, index) => SizedBox(
                width: 56,
                child: buttonFor(values[index]),
              ),
            )
          : Row(
              children: [
                for (final value in values)
                  Expanded(
                    child: Padding(
                      padding: EdgeInsets.only(
                        right: value == values.last ? 0 : 8,
                      ),
                      child: buttonFor(value),
                    ),
                  ),
              ],
            ),
    );
  }
}

/// A caption over a row of buttons that takes whatever height is left.
///
/// The buttons expand into the remaining space rather than being a fixed size,
/// which is what lets the hole screen fit on one screen without scrolling and
/// still grow the tap targets on a larger phone.
class _LabelledRow extends StatelessWidget {
  const _LabelledRow({required this.label, required this.child});

  final String label;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          label.toUpperCase(),
          style: theme.textTheme.labelMedium?.copyWith(
            letterSpacing: 0.8,
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 6),
        Expanded(child: child),
      ],
    );
  }
}

class _MarkButton extends StatelessWidget {
  const _MarkButton({
    required this.symbol,
    required this.selected,
    required this.onTap,
    this.neutral = false,
  });

  final String symbol;
  final bool selected;
  final VoidCallback onTap;

  /// Numbers carry no good/bad meaning, so they select in the theme colour
  /// rather than the grade palette.
  final bool neutral;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final fill = neutral ? scheme.primary : markColor(symbol, scheme);

    return Material(
      color: selected ? fill : scheme.surfaceContainerHighest,
      borderRadius: BorderRadius.circular(14),
      child: InkWell(
        borderRadius: BorderRadius.circular(14),
        onTap: onTap,
        // Spelled out for screen readers, and it documents the clear-on-retap
        // behaviour for anyone who cannot see the selected state.
        child: Semantics(
          selected: selected,
          hint: selected ? 'Selected. Tap again to clear.' : null,
          child: Center(
            child: Text(
              symbol,
              style: TextStyle(
                fontSize: 26,
                fontWeight: FontWeight.w700,
                color: selected ? Colors.white : scheme.onSurfaceVariant,
              ),
            ),
          ),
        ),
      ),
    );
  }
}
