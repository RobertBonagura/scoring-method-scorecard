import type {
  ApiError,
  LogEntry,
  Score,
  Scorecard,
  ScorecardList,
  ScorecardStatus,
  ScorePatch,
} from './types';

/**
 * Result of an API call. `ok` mirrors the HTTP 2xx check rather than throwing,
 * because this client's whole job is to show non-2xx responses rather than hide
 * them. `transportError` is set only when the request never reached the server.
 */
export interface ApiResult<T> {
  ok: boolean;
  status: number | null;
  data: T | null;
  error: ApiError['error'] | null;
  transportError?: string;
}

export type LogSink = (entry: Omit<LogEntry, 'id'>) => void;

function isApiError(body: unknown): body is ApiError {
  return (
    typeof body === 'object' &&
    body !== null &&
    'error' in body &&
    typeof (body as ApiError).error === 'object'
  );
}

async function request<T>(
  method: string,
  path: string,
  body: unknown,
  log: LogSink,
): Promise<ApiResult<T>> {
  const startedAt = performance.now();
  const at = new Date().toISOString();

  let response: Response;
  try {
    response = await fetch(path, {
      method,
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (err) {
    // Almost always "the Go server isn't running" — worth surfacing distinctly
    // from a real HTTP error so you know where to look.
    const transportError = err instanceof Error ? err.message : String(err);
    log({
      at,
      method,
      path,
      status: null,
      durationMs: Math.round(performance.now() - startedAt),
      requestId: null,
      requestBody: body ?? null,
      responseBody: null,
      transportError,
    });
    return { ok: false, status: null, data: null, error: null, transportError };
  }

  const durationMs = Math.round(performance.now() - startedAt);
  const text = await response.text();

  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }

  log({
    at,
    method,
    path,
    status: response.status,
    durationMs,
    requestId: response.headers.get('X-Request-Id'),
    requestBody: body ?? null,
    responseBody: parsed,
  });

  if (!response.ok) {
    return {
      ok: false,
      status: response.status,
      data: null,
      error: isApiError(parsed)
        ? parsed.error
        : { code: 'unexpected_response', message: text || response.statusText },
    };
  }

  return { ok: true, status: response.status, data: parsed as T, error: null };
}

export interface HealthResponse {
  status: string;
}

export const api = {
  healthz: (log: LogSink) => request<HealthResponse>('GET', '/healthz', undefined, log),

  readyz: (log: LogSink) => request<HealthResponse>('GET', '/readyz', undefined, log),

  startRound: (courseId: string, userId: string, log: LogSink) =>
    request<Scorecard>(
      'POST',
      `/courses/${encodeURIComponent(courseId)}/start_round`,
      { user_id: userId },
      log,
    ),

  getRound: (scorecardId: string, log: LogSink) =>
    request<Scorecard>('GET', `/scorecards/${encodeURIComponent(scorecardId)}`, undefined, log),

  listRounds: (filters: RoundFilters, log: LogSink) => {
    // Only non-empty filters go on the query string, so the logged path shows
    // exactly which filters were actually sent.
    const params = new URLSearchParams();
    if (filters.userId) params.set('user_id', filters.userId);
    if (filters.status) params.set('status', filters.status);
    if (filters.limit) params.set('limit', String(filters.limit));
    const query = params.toString();

    return request<ScorecardList>('GET', query ? `/scorecards?${query}` : '/scorecards', undefined, log);
  },

  // Returns only the patched score, not the whole card — the caller merges it
  // back in. Keys absent from `patch` are left alone server-side; keys sent as
  // null clear that grade.
  patchScore: (scorecardId: string, scoreId: string, patch: ScorePatch, log: LogSink) =>
    request<Score>(
      'PATCH',
      `/scorecards/${encodeURIComponent(scorecardId)}/scores/${encodeURIComponent(scoreId)}`,
      patch,
      log,
    ),

  publishRound: (scorecardId: string, log: LogSink) =>
    request<Scorecard>(
      'POST',
      `/scorecards/${encodeURIComponent(scorecardId)}/publish`,
      undefined,
      log,
    ),

  // 204 No Content, so there is no response body to type.
  deleteRound: (scorecardId: string, log: LogSink) =>
    request<null>('DELETE', `/scorecards/${encodeURIComponent(scorecardId)}`, undefined, log),
};

export interface RoundFilters {
  userId?: string;
  status?: ScorecardStatus | '';
  limit?: number;
}
