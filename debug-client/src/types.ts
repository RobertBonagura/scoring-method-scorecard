// Wire types mirroring internal/api's hand-written response structs. They are
// duplicated here on purpose: the Go side keeps its wire contract explicit, and
// so does the client, so a schema change cannot silently reshape either end.

export type ZoneResult = 'CHECK' | 'X' | 'O';
export type DownInThree = 'CHECK' | 'X';
export type ShortPutt = 'CHECK' | 'X' | 'PLUS';
export type ScorecardStatus = 'IN_PROGRESS' | 'PUBLISHED';

export interface Score {
  id: string;
  hole_id: string;
  hole_number: number;
  par: number;
  yards: number;
  enter_zone_result: ZoneResult | null;
  down_in_three_result: DownInThree | null;
  short_putt_result: ShortPutt | null;
  total_putts: number | null;
  total_strokes: number | null;
}

/**
 * Body for PATCH /scorecards/{id}/scores/{id}.
 *
 * Leaving a key out and sending it as `null` mean different things: out means
 * "leave that column alone", `null` means "clear that grade back to not
 * recorded". `JSON.stringify` drops `undefined` values and keeps `null`, so
 * building this object with `undefined` for the fields to skip produces exactly
 * the right wire body with no extra work.
 */
export interface ScorePatch {
  enter_zone_result?: ZoneResult | null;
  down_in_three_result?: DownInThree | null;
  short_putt_result?: ShortPutt | null;
  total_putts?: number | null;
  total_strokes?: number | null;
}

export interface Scorecard {
  id: string;
  course_id: string;
  user_id: string;
  date: string;
  status: ScorecardStatus;
  scores: Score[];
}

/**
 * The list-view shape from GET /scorecards. It deliberately carries no score
 * rows — only the counts — so fetching a list of rounds stays cheap. Load the
 * full card with GET /scorecards/{id}.
 */
export interface ScorecardSummary {
  id: string;
  course_id: string;
  course_name: string;
  user_id: string;
  date: string;
  status: ScorecardStatus;
  hole_count: number;
  holes_recorded: number;
}

export interface ScorecardList {
  scorecards: ScorecardSummary[];
}

/** The single error envelope every non-2xx response uses. */
export interface ApiError {
  error: {
    code: string;
    message: string;
    details?: Record<string, unknown>;
  };
}

/** One entry in the request log panel. */
export interface LogEntry {
  id: number;
  at: string;
  method: string;
  path: string;
  status: number | null;
  durationMs: number;
  requestId: string | null;
  requestBody: unknown;
  responseBody: unknown;
  transportError?: string;
}
