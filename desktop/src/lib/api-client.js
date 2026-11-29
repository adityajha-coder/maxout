import { getEngineInfo, resetEngineInfo } from './engine';
import {
  createRunSchema,
  errorBodySchema,
  healthSchema,
  reportSchema,
  runDetailsSchema,
  runListSchema,
} from './schemas';

const TIMEOUT_MS = 5000;

/**
 * Every failure from the engine API.
 * `code` is the engine's own error code, or one of: `unreachable`, `timeout`,
 * `engine_config`, `invalid_response`, `http_<status>`.
 */
export class ApiError extends Error {
  /** @param {{ code: string, message: string, status?: number, cause?: unknown }} details */
  constructor({ code, message, status, cause }) {
    super(message, { cause });
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
  }
}

const unreachable = (cause) =>
  new ApiError({ code: 'unreachable', message: 'Engine unreachable', cause });

async function getTransport() {
  // The DEV check lets Vite drop the mock from production builds.
  if (import.meta.env.DEV && import.meta.env.VITE_ENGINE_MOCK === 'true') {
    const { mockFetch } = await import('./mock-engine');
    return mockFetch;
  }
  return (url, init) => fetch(url, init);
}

async function toHttpError(response) {
  const body = await response.json().catch(() => null);
  const parsed = errorBodySchema.safeParse(body);
  return new ApiError({
    status: response.status,
    code: parsed.success ? parsed.data.error.code : `http_${response.status}`,
    message: parsed.success
      ? parsed.data.error.message
      : `Engine request failed (${response.status})`,
  });
}

/** Sends one authenticated request and returns the successful `Response`. */
async function send(path, { method = 'GET', body, signal, accept = 'application/json' } = {}) {
  let engine;
  try {
    engine = await getEngineInfo();
  } catch (cause) {
    throw new ApiError({ code: 'engine_config', message: 'Engine not configured', cause });
  }

  const transport = await getTransport();
  const headers = { Accept: accept, Authorization: `Bearer ${engine.token}` };
  if (body !== undefined) headers['Content-Type'] = 'application/json';

  let response;
  try {
    response = await transport(`${engine.baseUrl}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
    });
  } catch (cause) {
    if (signal?.aborted) throw cause;
    resetEngineInfo();
    throw unreachable(cause);
  }

  if (!response.ok) {
    if (response.status === 401) resetEngineInfo();
    throw await toHttpError(response);
  }
  return response;
}

async function readJson(response, schema) {
  const text = await response.text();
  let data;
  try {
    data = JSON.parse(text);
  } catch (cause) {
    throw new ApiError({ code: 'invalid_response', message: 'Invalid engine response', cause });
  }
  const result = schema.safeParse(data);
  if (!result.success) {
    throw new ApiError({
      code: 'invalid_response',
      message: 'Invalid engine response',
      cause: result.error,
    });
  }
  return result.data;
}

/** A request with a timeout. Without a `schema` the response body is ignored. */
async function request(path, { schema, signal, ...options } = {}) {
  const controller = new AbortController();
  const abort = () => controller.abort();
  let timedOut = false;
  const timer = setTimeout(() => {
    timedOut = true;
    abort();
  }, TIMEOUT_MS);
  signal?.addEventListener('abort', abort, { once: true });
  if (signal?.aborted) abort();

  try {
    const response = await send(path, { ...options, signal: controller.signal });
    return schema ? await readJson(response, schema) : undefined;
  } catch (error) {
    if (signal?.aborted) throw error; // cancelled by the caller
    if (timedOut) {
      throw new ApiError({ code: 'timeout', message: 'Engine timed out', cause: error });
    }
    throw error instanceof ApiError ? error : unreachable(error);
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener('abort', abort);
  }
}

const runPath = (id) => `/runs/${encodeURIComponent(id)}`;

/** Typed access to every engine endpoint. All methods reject with {@link ApiError}. */
export const api = {
  /** GET /health */
  getHealth: ({ signal } = {}) => request('/health', { schema: healthSchema, signal }),

  /** POST /runs. Rejects with status 409 when a run is already active. */
  createRun: (config) =>
    request('/runs', { method: 'POST', body: config, schema: createRunSchema }),

  /** GET /runs */
  listRuns: ({ signal } = {}) => request('/runs', { schema: runListSchema, signal }),

  /** GET /runs/{id} */
  getRun: (id, { signal } = {}) => request(runPath(id), { schema: runDetailsSchema, signal }),

  /**
   * GET /runs/{id}/stream. Resolves with the raw SSE `Response` (no timeout);
   * the caller reads `response.body` and cancels through `signal`.
   */
  openRunStream: (id, { signal } = {}) =>
    send(`${runPath(id)}/stream`, { signal, accept: 'text/event-stream' }),

  /** DELETE /runs/{id}. Stops a running run, or deletes a finished one. */
  stopOrDeleteRun: (id) => request(runPath(id), { method: 'DELETE' }),

  /** GET /runs/{id}/report?format=json */
  getReport: (id, { signal } = {}) =>
    request(`${runPath(id)}/report?format=json`, { schema: reportSchema, signal }),
};
