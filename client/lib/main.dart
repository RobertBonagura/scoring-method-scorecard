import 'package:flutter/material.dart';

import 'api/client.dart';
import 'screens/rounds_screen.dart';

void main() {
  runApp(ScorecardApp(api: ScorecardApi()));
}

class ScorecardApp extends StatelessWidget {
  const ScorecardApp({super.key, required this.api});

  final ScorecardApi api;

  @override
  Widget build(BuildContext context) {
    final base = ThemeData(
      colorScheme: ColorScheme.fromSeed(seedColor: const Color(0xFF2E7D32)),
      useMaterial3: true,
    );

    // The type is a step up from Material's default: this gets read at arm's
    // length, outdoors, in sunlight.
    //
    // Scaling the typography rather than `base.textTheme` is deliberate. A
    // theme's text styles carry no font sizes at all — the sizes live in these
    // geometry themes and get merged in per-locale when the theme is resolved —
    // so `textTheme.apply(fontSizeFactor:)` asserts on a null size instead of
    // scaling anything.
    final type = base.typography;
    const factor = 1.05;

    return MaterialApp(
      title: 'Scoring Method',
      theme: base.copyWith(
        typography: type.copyWith(
          englishLike: type.englishLike.apply(fontSizeFactor: factor),
          dense: type.dense.apply(fontSizeFactor: factor),
          tall: type.tall.apply(fontSizeFactor: factor),
        ),
      ),
      home: RoundsScreen(api: api),
    );
  }
}
