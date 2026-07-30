import { useCallback, useEffect, useRef, useState } from 'react';

import { api, type LogSink } from './api';
import HealthPanel from './components/HealthPanel';
import RequestLog from './components/RequestLog';
import RoundsPanel from './components/RoundsPanel';
import ScorecardTable from './components/ScorecardTable';
import StartRoundForm from './components/StartRoundForm';
import type { LogEntry, Scorecard } from './types';

const STORAGE_KEY = 'scorecard.lastRoundId';
const MAX_LOG_ENTRIES = 50;

export default function App() {
  const [card, setCard] = useState<Scorecard | null>(null);
  const [entries, setEntries] = useState<LogEntry[]>([]);
  // Bumped whenever a round is created or published, to tell the rounds list it
  // is stale without lifting the list itself into this component.
  const [refreshKey, setRefreshKey] = useState(0);
  // A ref, not state: this is only a React key source, so bumping it must not
  // trigger a render of its own.
  const nextId = useRef(1);

  const log = useCallback<LogSink>((entry) => {
    const id = nextId.current++;
    setEntries((prev) => [{ id, ...entry }, ...prev].slice(0, MAX_LOG_ENTRIES));
  }, []);

  // Only the id is persisted, and the card itself is re-fetched. Stashing the
  // whole card used to be necessary because there was no read endpoint; now that
  // GET /scorecards/{id} exists, a reload shows current server state rather than
  // whatever was in localStorage.
  useEffect(() => {
    const storedId = localStorage.getItem(STORAGE_KEY);
    if (!storedId) return;

    void api.getRound(storedId, log).then((result) => {
      if (result.data) setCard(result.data);
      // A 404 means it was deleted since the last visit — drop the stale id.
      else if (result.status === 404) localStorage.removeItem(STORAGE_KEY);
    });
  }, [log]);

  const openCard = useCallback((next: Scorecard) => {
    setCard(next);
    localStorage.setItem(STORAGE_KEY, next.id);
  }, []);

  // start_round adds a row the list does not know about. Publish and delete are
  // issued from inside the list, which refetches itself, so they do not come
  // through here.
  const openNewCard = useCallback(
    (next: Scorecard) => {
      openCard(next);
      setRefreshKey((k) => k + 1);
    },
    [openCard],
  );

  const closeCard = useCallback(() => {
    setCard(null);
    localStorage.removeItem(STORAGE_KEY);
  }, []);

  const handleDeleted = useCallback(
    (deletedId: string) => {
      if (card?.id === deletedId) closeCard();
    },
    [card, closeCard],
  );

  return (
    <div className="app">
      <header>
        <h1>Scoring Method — debug client</h1>
        <p className="note">
          Exercises the endpoints that exist today: <code>GET /healthz</code>,{' '}
          <code>GET /readyz</code>, <code>POST /courses/{'{course_id}'}/start_round</code>,{' '}
          <code>GET /scorecards</code>, <code>GET /scorecards/{'{id}'}</code>,{' '}
          <code>PATCH /scorecards/{'{id}'}/scores/{'{id}'}</code>,{' '}
          <code>POST /scorecards/{'{id}'}/publish</code>, <code>DELETE /scorecards/{'{id}'}</code>.
          Requests go to the Vite dev proxy, which forwards to the Go server on :8080.
        </p>
      </header>

      <HealthPanel log={log} />
      <StartRoundForm log={log} onStarted={openNewCard} onLoadCard={openCard} />
      <RoundsPanel
        log={log}
        selectedId={card?.id ?? null}
        onLoaded={openCard}
        onDeleted={handleDeleted}
        refreshKey={refreshKey}
      />
      {card && (
        <ScorecardTable card={card} log={log} onCardChange={setCard} onClear={closeCard} />
      )}
      <RequestLog entries={entries} onClear={() => setEntries([])} />
    </div>
  );
}
