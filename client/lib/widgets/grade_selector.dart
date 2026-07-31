import 'package:flutter/material.dart';

/// One graded category on a hole: a label and the mutually exclusive options.
///
/// Tapping the already-selected option clears it back to "not recorded" rather
/// than doing nothing. That is the only way to undo a mis-tap, and it is the one
/// UI path that exercises the API's explicit-null contract — sending null for a
/// grade is different from omitting it, and clearing is what sends the null.
class GradeSelector<T> extends StatelessWidget {
  const GradeSelector({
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
    final theme = Theme.of(context);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: theme.textTheme.labelLarge),
        const SizedBox(height: 8),
        Row(
          children: [
            for (final option in options)
              Padding(
                padding: const EdgeInsets.only(right: 8),
                child: _GradeButton(
                  label: labelOf(option),
                  selected: option == selected,
                  onTap: () => onChanged(option == selected ? null : option),
                ),
              ),
          ],
        ),
      ],
    );
  }
}

class _GradeButton extends StatelessWidget {
  const _GradeButton({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return SizedBox(
      width: 64,
      height: 56,
      child: Material(
        color: selected ? scheme.primary : scheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(12),
        child: InkWell(
          borderRadius: BorderRadius.circular(12),
          onTap: onTap,
          // Spelled out for screen readers, and it documents the clear-on-retap
          // behaviour for anyone who cannot see the selected state.
          child: Semantics(
            selected: selected,
            hint: selected ? 'Selected. Tap again to clear.' : null,
            child: Center(
              child: Text(
                label,
                style: TextStyle(
                  fontSize: 22,
                  fontWeight: FontWeight.w600,
                  color: selected ? scheme.onPrimary : scheme.onSurfaceVariant,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// A small integer field with the same clear-on-demand behaviour as the grade
/// buttons, used for total putts and total strokes.
class CountStepper extends StatelessWidget {
  const CountStepper({
    super.key,
    required this.label,
    required this.value,
    required this.onChanged,
    this.minimum = 0,
  });

  final String label;
  final int? value;

  /// Called with the new count, or null when the player cleared it.
  final ValueChanged<int?> onChanged;
  final int minimum;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final current = value;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: theme.textTheme.labelLarge),
        const SizedBox(height: 8),
        Row(
          children: [
            IconButton.filledTonal(
              onPressed: current == null || current <= minimum
                  ? null
                  : () => onChanged(current - 1),
              icon: const Icon(Icons.remove),
            ),
            SizedBox(
              width: 56,
              child: Text(
                current?.toString() ?? '—',
                textAlign: TextAlign.center,
                style: theme.textTheme.headlineSmall,
              ),
            ),
            IconButton.filledTonal(
              onPressed: () => onChanged((current ?? minimum - 1) + 1),
              icon: const Icon(Icons.add),
            ),
            if (current != null)
              TextButton(
                onPressed: () => onChanged(null),
                child: const Text('Clear'),
              ),
          ],
        ),
      ],
    );
  }
}
