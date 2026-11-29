
import { z } from 'zod';

const count = z.number().int().nonnegative();
const countMap = z.record(z.string(), count);

/** Result of the Tauri command `get_engine_info`. */
export const tauriEngineInfoSchema = z.object({
  port: z.number().int().min(1).max(65535),
  token: z.string().min(1),
});

/** Engine location used by the browser fallback (VITE_ENGINE_URL / VITE_ENGINE_TOKEN). */
export const engineInfoSchema = z.object({
  baseUrl: z.string().url(),
  token: z.string().min(1),
});

/** Error body: `{"error":{"code","message"}}`. */
export const errorBodySchema = z.object({
  error: z.object({ code: z.string(), message: z.string() }),
});

export const healthSchema = z.object({
  status: z.literal('ok'),
  version: z.string(),
});

export const createRunSchema = z.object({ id: z.string().min(1) });

export const runStatusSchema = z.enum(['pending', 'running', 'completed', 'stopped', 'failed']);

export const patternSchema = z.discriminatedUnion('type', [
  z.object({ type: z.literal('constant'), params: z.object({ rps: z.number() }) }),
  z.object({
    type: z.literal('ramp'),
    params: z.object({ start_rps: z.number(), end_rps: z.number() }),
  }),
  z.object({
    type: z.literal('step'),
    params: z.object({
      start_rps: z.number(),
      step_rps: z.number(),
      step_duration_s: z.number(),
    }),
  }),
  z.object({
    type: z.literal('spike'),
    params: z.object({
      base_rps: z.number(),
      spike_rps: z.number(),
      spike_at_s: z.number(),
      spike_duration_s: z.number(),
    }),
  }),
  z.object({
    type: z.literal('breakpoint'),
    params: z.object({
      start_rps: z.number(),
      step_rps: z.number(),
      step_duration_s: z.number(),
      max_rps: z.number(),
    }),
  }),
]);

/** Shape of a RunConfig as returned by the engine. Form validation rules belong to run-config. */
export const runConfigSchema = z.object({
  name: z.string(),
  target: z.object({
    url: z.string(),
    method: z.string(),
    headers: z.record(z.string(), z.string()).nullish(),
    body: z.string().nullish(),
    timeout_ms: z.number(),
  }),
  pattern: patternSchema,
  duration_s: z.number(),
  max_concurrency: z.number(),
  thresholds: z.object({ p95_ms: z.number(), error_rate_pct: z.number() }).nullish(),
});

export const latencySchema = z.object({
  min: z.number(),
  mean: z.number(),
  p50: z.number(),
  p90: z.number(),
  p95: z.number(),
  p99: z.number(),
  max: z.number(),
});

/** SSE `snapshot` event. */
export const snapshotSchema = z.object({
  t_ms: z.number(),
  target_rps: z.number(),
  actual_rps: z.number(),
  active_workers: count,
  dropped: count,
  total: count,
  errors: count,
  error_rate_pct: z.number(),
  latency_ms: latencySchema,
  status_codes: countMap,
  error_kinds: z.object({ timeout: count, connection: count, dns: count, other: count }),
});

/** SSE `step` event. */
export const stepEventSchema = z.object({ step: count, target_rps: z.number() });

/** SSE `error` event. */
export const streamErrorSchema = z.object({ code: z.string(), message: z.string() });

/** SSE `done` event, also embedded in run details once a run has finished. */
export const summarySchema = z.object({
  run_id: z.string(),
  status: runStatusSchema,
  started_at: z.string(),
  finished_at: z.string(),
  total: count,
  errors: count,
  avg_rps: z.number(),
  latency_ms: latencySchema,
  status_codes: countMap,
  max_sustainable_rps: z.number().nullish(),
  breach: z.object({ reason: z.string(), at_rps: z.number(), value: z.number() }).nullish(),
  // A Go nil slice serialises to null.
  series: z
    .array(snapshotSchema)
    .nullish()
    .transform((series) => series ?? []),
});

/*
 * ASSUMPTION: the API contract does not spell out the fields of `GET /runs`,
 * `GET /runs/{id}` or the report. Confirm these three with the engine before F3/F4.
 * `passthrough()` keeps any extra fields the engine sends.
 */
export const runListItemSchema = z
  .object({ id: z.string(), name: z.string(), status: runStatusSchema })
  .passthrough();

export const runListSchema = z.array(runListItemSchema);

export const runDetailsSchema = z
  .object({
    id: z.string(),
    status: runStatusSchema,
    config: runConfigSchema,
    summary: summarySchema.nullish(),
  })
  .passthrough();

export const reportSchema = z.object({}).passthrough();
