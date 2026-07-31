import { useState } from 'react';

import { api, type LogSink } from '../api';
import type { ApiError, Scorecard } from '../types';

// The UUIDs seeded by db/migrations/00002_seed_course.sql, so a fresh database
// works without looking anything up first.
const SEED_COURSE_ID = '11111111-1111-4111-8111-111111111111';
const SEED_USER_ID = '22222222-2222-4222-8222-222222222222';

export default function StartRoundForm({
  log,
  onStarted,
  onLoadCard,
}: {
  log: LogSink;
  onStarted: (card: Scorecard) => void;
  /** Opens an existing card — used to resume the round a 409 points at. */
  onLoadCard: (card: Scorecard) => void;
}) {
  const [courseId, setCourseId] = useState(SEED_COURSE_ID);
  const [userId, setUserId] = useState(SEED_USER_ID);
  const [pending, setPending] = useState(false);
  const [resuming, setResuming] = useState(false);
  const [error, setError] = useState<ApiError['error'] | null>(null);
  const [transportError, setTransportError] = useState<string | null>(null);

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setTransportError(null);

    const result = await api.startRound(courseId.trim(), userId.trim(), log);
    setPending(false);

    if (result.data) {
      onStarted(result.data);
      return;
    }
    setError(result.error);
    setTransportError(result.transportError ?? null);
  }

  // A 409 carries the open card's id precisely so the client can resume it.
  const activeCardId = error?.details?.scorecard_id;

  async function resume(scorecardId: string) {
    setResuming(true);
    const result = await api.getRound(scorecardId, log);
    setResuming(false);
    if (result.data) {
      onLoadCard(result.data);
      setError(null);
    }
  }

  return (
    <section className="card">
      <h2>Start a round</h2>
      <form onSubmit={submit}>
        <label>
          course_id
          <input value={courseId} onChange={(e) => setCourseId(e.target.value)} spellCheck={false} />
        </label>
        <label>
          user_id
          <input value={userId} onChange={(e) => setUserId(e.target.value)} spellCheck={false} />
        </label>
        <div className="row">
          <button type="submit" disabled={pending}>
            {pending ? 'Starting…' : 'POST start_round'}
          </button>
          <button
            type="button"
            className="secondary"
            onClick={() => {
              setCourseId(SEED_COURSE_ID);
              setUserId(SEED_USER_ID);
            }}
          >
            Reset to seed IDs
          </button>
        </div>
      </form>

      {transportError && (
        <div className="alert">
          <strong>Could not reach the API.</strong>
          <p>{transportError}</p>
          <p className="note">Is the Go server running? `make db-up &amp;&amp; make migrate &amp;&amp; make run`</p>
        </div>
      )}

      {error && (
        <div className="alert">
          <strong>{error.code}</strong>
          <p>{error.message}</p>
          {typeof activeCardId === 'string' && (
            <>
              <p className="note">
                Open scorecard: <code>{activeCardId}</code> — this user has to publish or delete it
                before starting another round.
              </p>
              <div className="row">
                <button
                  type="button"
                  className="secondary"
                  onClick={() => void resume(activeCardId)}
                  disabled={resuming}
                >
                  {resuming ? 'Loading…' : 'Resume that round'}
                </button>
              </div>
            </>
          )}
        </div>
      )}
    </section>
  );
}
