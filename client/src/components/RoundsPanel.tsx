import { useCallback, useEffect, useState } from 'react';

import { api, type LogSink, type RoundFilters } from '../api';
import type { ApiError, Scorecard, ScorecardStatus, ScorecardSummary } from '../types';

// The seeded user, so the filter box is useful on a fresh database.
const SEED_USER_ID = '22222222-2222-4222-8222-222222222222';

export default function RoundsPanel({
  log,
  selectedId,
  onLoaded,
  onDeleted,
  refreshKey,
}: {
  log: LogSink;
  /** Highlights the row whose card is currently open below. */
  selectedId: string | null;
  onLoaded: (card: Scorecard) => void;
  onDeleted: (scorecardId: string) => void;
  /** Bumped by the parent after a start/publish so the list refetches. */
  refreshKey: number;
}) {
  const [rounds, setRounds] = useState<ScorecardSummary[]>([]);
  const [userId, setUserId] = useState('');
  const [status, setStatus] = useState<ScorecardStatus | ''>('');
  const [pending, setPending] = useState(false);
  // Keyed by scorecard id: which row's button is mid-request, so only that row
  // shows a spinner rather than the whole list locking up.
  const [busyRow, setBusyRow] = useState<string | null>(null);
  const [error, setError] = useState<ApiError['error'] | null>(null);

  const fetchRounds = useCallback(
    async (filters: RoundFilters) => {
      setPending(true);
      setError(null);
      const result = await api.listRounds(filters, log);
      setPending(false);

      if (result.data) {
        setRounds(result.data.scorecards);
        return;
      }
      setError(result.error);
    },
    [log],
  );

  // Refetch on mount, whenever the filters change, and whenever the parent
  // signals that a round was started or published.
  useEffect(() => {
    void fetchRounds({ userId, status });
  }, [fetchRounds, userId, status, refreshKey]);

  async function load(id: string) {
    setBusyRow(id);
    const result = await api.getRound(id, log);
    setBusyRow(null);
    if (result.data) onLoaded(result.data);
    else setError(result.error);
  }

  async function publish(id: string) {
    setBusyRow(id);
    const result = await api.publishRound(id, log);
    setBusyRow(null);
    if (result.data) {
      onLoaded(result.data);
      void fetchRounds({ userId, status });
      return;
    }
    setError(result.error);
  }

  async function remove(id: string) {
    // A round is real user data, so deleting one asks first — the request log
    // below is the only other record that it existed.
    if (!confirm(`Delete scorecard ${id}? Its 18 score rows go with it.`)) return;

    setBusyRow(id);
    const result = await api.deleteRound(id, log);
    setBusyRow(null);
    if (result.ok) {
      onDeleted(id);
      void fetchRounds({ userId, status });
      return;
    }
    setError(result.error);
  }

  return (
    <section className="card">
      <div className="card-head">
        <h2>Rounds</h2>
        <button
          className="secondary"
          onClick={() => void fetchRounds({ userId, status })}
          disabled={pending}
        >
          {pending ? 'Loading…' : 'GET /scorecards'}
        </button>
      </div>

      <div className="row filters">
        <label>
          user_id filter
          <input
            value={userId}
            onChange={(e) => setUserId(e.target.value.trim())}
            placeholder="any user"
            spellCheck={false}
          />
        </label>
        <label>
          status filter
          <select value={status} onChange={(e) => setStatus(e.target.value as ScorecardStatus | '')}>
            <option value="">any</option>
            <option value="IN_PROGRESS">IN_PROGRESS</option>
            <option value="PUBLISHED">PUBLISHED</option>
          </select>
        </label>
        <button className="secondary" type="button" onClick={() => setUserId(SEED_USER_ID)}>
          Use seed user
        </button>
      </div>

      {error && (
        <div className="alert">
          <strong>{error.code}</strong>
          <p>{error.message}</p>
        </div>
      )}

      {rounds.length === 0 ? (
        <p className="note">
          No rounds match. Start one above, or clear the filters.
        </p>
      ) : (
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>Date</th>
                <th>Course</th>
                <th>Status</th>
                <th>Recorded</th>
                <th>scorecard_id</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rounds.map((r) => (
                <tr key={r.id} className={r.id === selectedId ? 'selected' : undefined}>
                  <td>{r.date || '—'}</td>
                  <td>{r.course_name}</td>
                  <td>
                    <span className={`pill ${r.status === 'PUBLISHED' ? 'pill-ok' : 'pill-warn'}`}>
                      {r.status}
                    </span>
                  </td>
                  <td className="num">
                    {r.holes_recorded} / {r.hole_count}
                  </td>
                  <td>
                    <code>{r.id}</code>
                  </td>
                  <td>
                    <div className="row row-tight">
                      <button
                        className="secondary"
                        onClick={() => void load(r.id)}
                        disabled={busyRow === r.id}
                      >
                        Load
                      </button>
                      <button
                        className="secondary"
                        onClick={() => void publish(r.id)}
                        disabled={busyRow === r.id || r.status === 'PUBLISHED'}
                        title={
                          r.status === 'PUBLISHED'
                            ? 'Already published — a second publish returns 409'
                            : 'POST /scorecards/{id}/publish'
                        }
                      >
                        Publish
                      </button>
                      <button
                        className="secondary danger"
                        onClick={() => void remove(r.id)}
                        disabled={busyRow === r.id}
                      >
                        Delete
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <p className="note">
        Publishing closes a round out, which is what frees the user to start their next one — the
        database allows only one <code>IN_PROGRESS</code> card per user.
      </p>
    </section>
  );
}
