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
    return MaterialApp(
      title: 'Scoring Method',
      theme: ThemeData(
        colorScheme: ColorScheme.fromSeed(seedColor: const Color(0xFF2E7D32)),
        useMaterial3: true,
      ),
      home: RoundsScreen(api: api),
    );
  }
}
