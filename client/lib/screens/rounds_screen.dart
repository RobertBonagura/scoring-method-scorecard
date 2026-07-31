import 'package:flutter/material.dart';

import '../api/client.dart';
import '../models/scorecard.dart';
import '../seed_ids.dart';
import '../state/round_store.dart';
import 'hole_entry_screen.dart';
import 'summary_screen.dart';

/// The rounds list: resume a round in progress, review a published one, or
/// start a new one.
class RoundsScreen extends StatefulWidget {
  const RoundsScreen({super.key, required this.api});

  final ScorecardApi api;

  @override
  State<RoundsScreen> createState() => _RoundsScreenState();
}

class _RoundsScreenState extends State<RoundsScreen> {
  List<ScorecardSummary>? _rounds;
  String? _error;
  bool _starting = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final result = await widget.api.listScorecards(userId: seedUserId);
    if (!mounted) return;

    setState(() {
      if (result.ok) {
        // In-progress first: the round you are playing is the one you opened
        // the app for.
        _rounds = [...result.data ?? const []]..sort((a, b) {
            if (a.status != b.status) {
              return a.status == ScorecardStatus.inProgress ? -1 : 1;
            }
            return b.date.compareTo(a.date);
          });
        _error = null;
      } else {
        _error = result.transportError ?? result.error?.message;
      }
    });
  }

  Future<void> _startRound() async {
    setState(() => _starting = true);

    final result = await widget.api.startRound(
      courseId: seedCourseId,
      userId: seedUserId,
    );

    if (!mounted) return;
    setState(() => _starting = false);

    if (result.ok && result.data != null) {
      await _openRound(result.data!);
      return;
    }

    // A round already open is not really an error: the server hands back the
    // open card's id precisely so the player can pick up where they left off.
    if (result.isError('round_in_progress')) {
      final existingId = result.error?.scorecardId;
      if (existingId != null) {
        await _offerResume(existingId);
        return;
      }
    }

    _showMessage(result.transportError ?? result.error?.message ?? 'could not start round');
  }

  Future<void> _offerResume(String scorecardId) async {
    final resume = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Round already in progress'),
        content: const Text(
          'You have an unfinished round. Resume it, or delete it to start over.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Resume'),
          ),
        ],
      ),
    );

    if (resume ?? false) {
      await _openRoundById(scorecardId);
    } else {
      await _load();
    }
  }

  Future<void> _openRoundById(String id) async {
    final result = await widget.api.getScorecard(id);
    if (!mounted) return;

    if (result.ok && result.data != null) {
      await _openRound(result.data!);
    } else {
      _showMessage(result.transportError ?? result.error?.message ?? 'could not open round');
    }
  }

  Future<void> _openRound(Scorecard card) async {
    final store = RoundStore(widget.api, card);

    await Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => card.isPublished
            ? SummaryScreen(store: store)
            : HoleEntryScreen(store: store),
      ),
    );

    // Counts on the list are stale after playing, so reload on the way back.
    await _load();
  }

  Future<void> _delete(ScorecardSummary summary) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Delete round?'),
        content: Text(
          summary.status == ScorecardStatus.published
              ? 'This published round will be permanently deleted.'
              : 'This unfinished round will be permanently deleted.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: const Text('Delete'),
          ),
        ],
      ),
    );

    if (!(confirmed ?? false)) return;

    final result = await widget.api.deleteScorecard(summary.id);
    if (!mounted) return;

    if (!result.ok) {
      _showMessage(result.transportError ?? result.error?.message ?? 'could not delete');
    }
    await _load();
  }

  void _showMessage(String message) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(message)));
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('Rounds'),
        actions: [
          IconButton(
            onPressed: _load,
            icon: const Icon(Icons.refresh),
            tooltip: 'Refresh',
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: _starting ? null : _startRound,
        icon: _starting
            ? const SizedBox(
                width: 18,
                height: 18,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            : const Icon(Icons.add),
        label: const Text('Start round'),
      ),
      body: RefreshIndicator(
        onRefresh: _load,
        child: _buildBody(),
      ),
    );
  }

  Widget _buildBody() {
    if (_error != null) {
      return _CenteredMessage(
        icon: Icons.cloud_off,
        title: 'Could not reach the API',
        detail: '$_error\n\nExpected at $apiBaseUrl',
        onRetry: _load,
      );
    }

    final rounds = _rounds;
    if (rounds == null) {
      return const Center(child: CircularProgressIndicator());
    }

    if (rounds.isEmpty) {
      return _CenteredMessage(
        icon: Icons.golf_course,
        title: 'No rounds yet',
        detail: 'Start a round to begin scoring.',
        onRetry: _load,
      );
    }

    return ListView.builder(
      itemCount: rounds.length,
      itemBuilder: (context, index) {
        final round = rounds[index];
        final inProgress = round.status == ScorecardStatus.inProgress;

        return ListTile(
          leading: CircleAvatar(
            child: Icon(inProgress ? Icons.edit : Icons.check),
          ),
          title: Text(round.courseName),
          subtitle: Text(
            '${round.date} · ${round.status.label} · '
            '${round.holesRecorded}/${round.holeCount} holes',
          ),
          trailing: IconButton(
            icon: const Icon(Icons.delete_outline),
            tooltip: 'Delete round',
            onPressed: () => _delete(round),
          ),
          onTap: () => _openRoundById(round.id),
        );
      },
    );
  }
}

class _CenteredMessage extends StatelessWidget {
  const _CenteredMessage({
    required this.icon,
    required this.title,
    required this.detail,
    required this.onRetry,
  });

  final IconData icon;
  final String title;
  final String detail;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    // Inside a scroll view so RefreshIndicator's pull-to-refresh still works
    // when there is nothing to scroll.
    return LayoutBuilder(
      builder: (context, constraints) => SingleChildScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        child: ConstrainedBox(
          constraints: BoxConstraints(minHeight: constraints.maxHeight),
          child: Center(
            child: Padding(
              padding: const EdgeInsets.all(32),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(icon, size: 48),
                  const SizedBox(height: 16),
                  Text(title, style: Theme.of(context).textTheme.titleMedium),
                  const SizedBox(height: 8),
                  Text(detail, textAlign: TextAlign.center),
                  const SizedBox(height: 16),
                  OutlinedButton(onPressed: onRetry, child: const Text('Retry')),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
