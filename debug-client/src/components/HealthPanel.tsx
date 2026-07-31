import { useState } from 'react';

import { api, type LogSink } from '../api';

type ProbeState = 'unknown' | 'checking' | 'ok' | 'down';

const label: Record<ProbeState, string> = {
  unknown: 'not checked',
  checking: 'checking…',
  ok: 'ok',
  down: 'down',
};

function Probe({
  name,
  note,
  state,
  onCheck,
}: {
  name: string;
  note: string;
  state: ProbeState;
  onCheck: () => void;
}) {
  return (
    <div className="probe">
      <div>
        <button onClick={onCheck} disabled={state === 'checking'}>
          GET /{name}
        </button>
        <span className={`pill pill-${state}`}>{label[state]}</span>
      </div>
      <p className="note">{note}</p>
    </div>
  );
}

export default function HealthPanel({ log }: { log: LogSink }) {
  const [live, setLive] = useState<ProbeState>('unknown');
  const [ready, setReady] = useState<ProbeState>('unknown');

  async function check(
    probe: (log: LogSink) => Promise<{ ok: boolean }>,
    set: (s: ProbeState) => void,
  ) {
    set('checking');
    const result = await probe(log);
    set(result.ok ? 'ok' : 'down');
  }

  return (
    <section className="card">
      <h2>Probes</h2>
      <div className="probes">
        <Probe
          name="healthz"
          note="Liveness. Never touches the database."
          state={live}
          onCheck={() => check(api.healthz, setLive)}
        />
        <Probe
          name="readyz"
          note="Readiness. Pings Postgres; 503 when unreachable."
          state={ready}
          onCheck={() => check(api.readyz, setReady)}
        />
      </div>
    </section>
  );
}
