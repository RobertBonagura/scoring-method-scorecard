import type { LogEntry } from '../types';

function statusClass(status: number | null) {
  if (status === null) return 'pill-down';
  if (status < 300) return 'pill-ok';
  if (status < 500) return 'pill-warn';
  return 'pill-down';
}

export default function RequestLog({
  entries,
  onClear,
}: {
  entries: LogEntry[];
  onClear: () => void;
}) {
  return (
    <section className="card">
      <div className="card-head">
        <h2>Request log</h2>
        <button className="secondary" onClick={onClear} disabled={entries.length === 0}>
          Clear
        </button>
      </div>

      {entries.length === 0 && <p className="note">No requests yet.</p>}

      {entries.map((entry) => (
        <details key={entry.id} className="log-entry">
          <summary>
            <span className={`pill ${statusClass(entry.status)}`}>{entry.status ?? 'ERR'}</span>
            <code>
              {entry.method} {entry.path}
            </code>
            <span className="note">{entry.durationMs} ms</span>
          </summary>
          <div className="log-body">
            {entry.requestId && (
              <p className="note">
                X-Request-Id: <code>{entry.requestId}</code>
              </p>
            )}
            {entry.transportError && <p className="note">transport error: {entry.transportError}</p>}
            {entry.requestBody !== null && (
              <>
                <h4>Request</h4>
                <pre>{JSON.stringify(entry.requestBody, null, 2)}</pre>
              </>
            )}
            {entry.responseBody !== null && (
              <>
                <h4>Response</h4>
                <pre>{JSON.stringify(entry.responseBody, null, 2)}</pre>
              </>
            )}
          </div>
        </details>
      ))}
    </section>
  );
}
