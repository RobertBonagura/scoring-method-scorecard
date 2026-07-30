import { useEffect, useState } from 'react';

import { api, type LogSink } from '../api';
import type { DownInThree, Scorecard, Score, ScorePatch, ShortPutt, ZoneResult } from '../types';

// Grade symbols as they appear on the paper scorecard (docs/THE_SCORING_METHOD.md §2).
const SYMBOL: Record<string, string> = {
  CHECK: '✓',
  X: '✗',
  O: 'O',
  PLUS: '+',
};

const ZONE_OPTIONS: ZoneResult[] = ['CHECK', 'X', 'O'];
const DOWN_OPTIONS: DownInThree[] = ['CHECK', 'X'];
const PUTT_OPTIONS: ShortPutt[] = ['CHECK', 'X', 'PLUS'];

function tally(scores: Score[], pick: (s: Score) => string | null, wanted: string) {
  return scores.filter((s) => pick(s) === wanted).length;
}

/**
 * A grade cell. The blank option is not decoration — picking it sends an
 * explicit `null`, which is how the API clears a grade back to "not recorded".
 * Every other field stays out of the request body entirely.
 */
function GradeSelect<T extends string>({
  value,
  options,
  disabled,
  onChange,
}: {
  value: T | null;
  options: T[];
  disabled: boolean;
  onChange: (next: T | null) => void;
}) {
  return (
    <select
      className={`grade-select ${value ? `grade-${value}` : 'empty'}`}
      value={value ?? ''}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value === '' ? null : (e.target.value as T))}
    >
      <option value="">—</option>
      {options.map((o) => (
        <option key={o} value={o}>
          {SYMBOL[o]} {o}
        </option>
      ))}
    </select>
  );
}

/**
 * A numeric cell that commits on blur rather than on every keystroke, so typing
 * "12" does not fire a PATCH for "1" first. An emptied box commits `null`.
 */
function NumberCell({
  value,
  min,
  disabled,
  onCommit,
}: {
  value: number | null;
  min: number;
  disabled: boolean;
  onCommit: (next: number | null) => void;
}) {
  const [draft, setDraft] = useState(value === null ? '' : String(value));

  // Re-sync when the server's value changes under us — after a patch elsewhere
  // in the row, or when a different card is loaded into the same cell.
  useEffect(() => {
    setDraft(value === null ? '' : String(value));
  }, [value]);

  function commit() {
    if (draft === '') {
      if (value !== null) onCommit(null);
      return;
    }
    const parsed = Number(draft);
    if (!Number.isInteger(parsed) || parsed !== value) onCommit(parsed);
  }

  return (
    <input
      className="num-cell"
      type="number"
      min={min}
      value={draft}
      disabled={disabled}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => {
        if (e.key === 'Enter') e.currentTarget.blur();
      }}
    />
  );
}

export default function ScorecardTable({
  card,
  log,
  onCardChange,
  onClear,
}: {
  card: Scorecard;
  log: LogSink;
  onCardChange: (next: Scorecard) => void;
  onClear: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const scores = [...card.scores].sort((a, b) => a.hole_number - b.hole_number);
  // Published cards are read-only; the API returns 409 scorecard_published, so
  // disabling the inputs matches what the server would do anyway.
  const editable = card.status === 'IN_PROGRESS';

  const recorded = scores.filter((s) => s.enter_zone_result !== null).length;
  const zoneHits = tally(scores, (s) => s.enter_zone_result, 'CHECK');
  const penalties = tally(scores, (s) => s.enter_zone_result, 'O');
  const downInThree = tally(scores, (s) => s.down_in_three_result, 'CHECK');
  const shortPuttMisses = tally(scores, (s) => s.short_putt_result, 'X');
  const totalPar = scores.reduce((sum, s) => sum + s.par, 0);
  const totalYards = scores.reduce((sum, s) => sum + s.yards, 0);
  const totalPutts = scores.reduce((sum, s) => sum + (s.total_putts ?? 0), 0);
  const totalStrokes = scores.reduce((sum, s) => sum + (s.total_strokes ?? 0), 0);

  // A hole counts as recorded once it has all four grades — the same rule the
  // server applies when deciding whether the card can be published.
  const missing = scores.filter(
    (s) =>
      s.enter_zone_result === null ||
      s.down_in_three_result === null ||
      s.short_putt_result === null ||
      s.total_putts === null,
  );

  /** Applies one PATCH and merges the returned score back into the open card. */
  async function patch(score: Score, body: ScorePatch) {
    setBusy(true);
    setError(null);

    const result = await api.patchScore(card.id, score.id, body, log);

    setBusy(false);
    if (result.data) {
      const updated = result.data;
      onCardChange({
        ...card,
        scores: card.scores.map((s) => (s.id === updated.id ? updated : s)),
      });
    } else {
      setError(result.error?.message ?? result.transportError ?? 'request failed');
    }
  }

  /**
   * Debug shortcut: grade every not-yet-complete hole so publish becomes
   * reachable without 70-odd clicks. One PATCH per hole, in sequence, so the
   * request log reads in order.
   */
  async function fillRemaining() {
    setBusy(true);
    setError(null);

    let next = card;
    for (const score of missing) {
      const result = await api.patchScore(
        card.id,
        score.id,
        {
          enter_zone_result: score.enter_zone_result ?? 'CHECK',
          down_in_three_result: score.down_in_three_result ?? 'CHECK',
          short_putt_result: score.short_putt_result ?? 'CHECK',
          total_putts: score.total_putts ?? 2,
        },
        log,
      );

      if (!result.data) {
        setError(result.error?.message ?? result.transportError ?? 'request failed');
        break;
      }
      const updated = result.data;
      next = { ...next, scores: next.scores.map((s) => (s.id === updated.id ? updated : s)) };
      onCardChange(next);
    }

    setBusy(false);
  }

  return (
    <section className="card">
      <div className="card-head">
        <h2>Scorecard</h2>
        <div className="row row-tight">
          {editable && missing.length > 0 && (
            <button className="secondary" onClick={fillRemaining} disabled={busy}>
              Fill remaining ({missing.length})
            </button>
          )}
          <button className="secondary" onClick={onClear}>
            Clear
          </button>
        </div>
      </div>

      {error && (
        <div className="alert">
          <strong>PATCH failed</strong>
          <p>{error}</p>
        </div>
      )}

      <dl className="meta">
        <div>
          <dt>scorecard_id</dt>
          <dd>
            <code>{card.id}</code>
          </dd>
        </div>
        <div>
          <dt>status</dt>
          <dd>
            <span className={`pill ${card.status === 'PUBLISHED' ? 'pill-ok' : 'pill-warn'}`}>
              {card.status}
            </span>
          </dd>
        </div>
        <div>
          <dt>date</dt>
          <dd>{card.date || '—'}</dd>
        </div>
        <div>
          <dt>holes recorded</dt>
          <dd>
            {recorded} / {scores.length}
          </dd>
        </div>
        <div>
          <dt>publishable</dt>
          <dd>
            {missing.length === 0 ? (
              <span className="pill pill-ok">YES</span>
            ) : (
              <span className="pill pill-warn">{missing.length} HOLE(S) SHORT</span>
            )}
          </dd>
        </div>
      </dl>

      <div className="table-scroll">
        <table>
          <thead>
            <tr>
              <th>Hole</th>
              <th>Par</th>
              <th>Yards</th>
              <th>Enter zone</th>
              <th>Down in 3</th>
              <th>Putt ≤ 4ft</th>
              <th>Putts</th>
              <th>Strokes</th>
            </tr>
          </thead>
          <tbody>
            {scores.map((s) => (
              <tr key={s.id}>
                <td className="num">{s.hole_number}</td>
                <td className="num">{s.par}</td>
                <td className="num">{s.yards}</td>
                <td>
                  <GradeSelect
                    value={s.enter_zone_result}
                    options={ZONE_OPTIONS}
                    disabled={!editable || busy}
                    onChange={(next) => patch(s, { enter_zone_result: next })}
                  />
                </td>
                <td>
                  <GradeSelect
                    value={s.down_in_three_result}
                    options={DOWN_OPTIONS}
                    disabled={!editable || busy}
                    onChange={(next) => patch(s, { down_in_three_result: next })}
                  />
                </td>
                <td>
                  <GradeSelect
                    value={s.short_putt_result}
                    options={PUTT_OPTIONS}
                    disabled={!editable || busy}
                    onChange={(next) => patch(s, { short_putt_result: next })}
                  />
                </td>
                <td className="num">
                  <NumberCell
                    value={s.total_putts}
                    min={0}
                    disabled={!editable || busy}
                    onCommit={(next) => patch(s, { total_putts: next })}
                  />
                </td>
                <td className="num">
                  <NumberCell
                    value={s.total_strokes}
                    min={1}
                    disabled={!editable || busy}
                    onCommit={(next) => patch(s, { total_strokes: next })}
                  />
                </td>
              </tr>
            ))}
          </tbody>
          <tfoot>
            <tr>
              <th>Total</th>
              <td className="num">{totalPar}</td>
              <td className="num">{totalYards}</td>
              <td>
                {zoneHits} ✓{penalties > 0 && <> / {penalties} O</>}
              </td>
              <td>{downInThree} ✓</td>
              <td>{shortPuttMisses > 0 ? `${shortPuttMisses} ✗` : '0 ✗'}</td>
              <td className="num">{totalPutts}</td>
              <td className="num">{totalStrokes}</td>
            </tr>
          </tfoot>
        </table>
      </div>

      <p className="note">
        Each control issues one <code>PATCH /scorecards/{'{id}'}/scores/{'{id}'}</code> carrying only
        the field you changed — watch the request log to see the body. Selecting the blank{' '}
        <code>—</code> option sends that field as an explicit <code>null</code>, which clears the
        grade; every other field is left out of the body and so left alone on the server. Numeric
        cells commit on blur. Publish needs all four grades on all 18 holes; publish and delete are
        in the Rounds panel above. <code>Clear</code> only closes the card here — it does not touch
        the server.
      </p>
    </section>
  );
}
