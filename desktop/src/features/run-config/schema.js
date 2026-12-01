import { z } from 'zod';

export const HTTP_METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD'];
export const BODY_METHODS = new Set(['POST', 'PUT', 'PATCH']);
export const PATTERN_TYPES = ['constant', 'ramp', 'step', 'spike', 'breakpoint'];

const positiveNum = (label) =>
  z.coerce
    .number({ invalid_type_error: `${label} must be a number` })
    .finite(`${label} must be finite`)
    .gt(0, `${label} must be > 0`);

const nonNegNum = (label) =>
  z.coerce
    .number({ invalid_type_error: `${label} must be a number` })
    .finite(`${label} must be finite`)
    .min(0, `${label} must be >= 0`);

const headerRowSchema = z
  .object({
    key: z.string(),
    value: z.string(),
  })
  .superRefine((row, ctx) => {
    if (!row.key.trim() && row.value.trim()) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['key'],
        message: 'Header name is required',
      });
    }
  });

export const runFormSchema = z
  .object({
    name: z.string(),
    target: z.object({
      url: z
        .string()
        .trim()
        .min(1, 'URL is required')
        .refine((val) => {
          try {
            const parsed = new URL(val);
            return (
              (parsed.protocol === 'http:' || parsed.protocol === 'https:') &&
              Boolean(parsed.hostname)
            );
          } catch {
            return false;
          }
        }, 'Enter a valid http:// or https:// URL'),
      method: z.enum(['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD']),
      headers: z.array(headerRowSchema),
      body: z.string(),
      timeout_ms: z.coerce
        .number({ invalid_type_error: 'Timeout must be a number' })
        .int('Timeout must be a whole number')
        .min(100, 'Timeout must be at least 100 ms'),
      follow_redirects: z.boolean().default(true),
      insecure_tls: z.boolean().default(false),
      http2: z.boolean().default(true),
      disable_keepalives: z.boolean().default(false),
    }),
    patternType: z.enum(['constant', 'ramp', 'step', 'spike', 'breakpoint']),
    constant: z.object({ rps: z.coerce.number() }),
    ramp: z.object({ start_rps: z.coerce.number(), end_rps: z.coerce.number() }),
    step: z.object({
      start_rps: z.coerce.number(),
      step_rps: z.coerce.number(),
      step_duration_s: z.coerce.number(),
    }),
    spike: z.object({
      base_rps: z.coerce.number(),
      spike_rps: z.coerce.number(),
      spike_at_s: z.coerce.number(),
      spike_duration_s: z.coerce.number(),
    }),
    breakpoint: z.object({
      start_rps: z.coerce.number(),
      step_rps: z.coerce.number(),
      step_duration_s: z.coerce.number(),
      max_rps: z.coerce.number(),
    }),
    duration_s: positiveNum('Duration'),
    warmup_s: nonNegNum('Warm-up'),
    max_concurrency: z.coerce
      .number({ invalid_type_error: 'Max concurrency must be a number' })
      .int('Max concurrency must be a whole number')
      .min(1, 'Must be at least 1')
      .max(100000, 'Must be at most 100,000'),
    thresholds: z.object({
      p95_ms: nonNegNum('p95 threshold'),
      error_rate_pct: nonNegNum('Error rate threshold').max(100, 'Must be <= 100%'),
    }),
    abort_on_error_rate_pct: nonNegNum('Safety abort threshold').max(100, 'Must be <= 100%'),
  })
  .superRefine((data, ctx) => {
    if (Number.isFinite(data.warmup_s) && data.warmup_s >= data.duration_s) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['warmup_s'],
        message: 'Warm-up must be less than duration',
      });
    }
    const checkPositive = (val, path, label) => {
      if (!Number.isFinite(val) || val <= 0) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path,
          message: `${label} must be > 0`,
        });
      }
    };

    const checkNonNeg = (val, path, label) => {
      if (!Number.isFinite(val) || val < 0) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path,
          message: `${label} must be >= 0`,
        });
      }
    };

    switch (data.patternType) {
      case 'constant':
        checkPositive(data.constant.rps, ['constant', 'rps'], 'RPS');
        break;
      case 'ramp':
        checkPositive(data.ramp.start_rps, ['ramp', 'start_rps'], 'Start RPS');
        checkPositive(data.ramp.end_rps, ['ramp', 'end_rps'], 'End RPS');
        break;
      case 'step':
        checkPositive(data.step.start_rps, ['step', 'start_rps'], 'Start RPS');
        checkPositive(data.step.step_rps, ['step', 'step_rps'], 'Step RPS');
        checkPositive(data.step.step_duration_s, ['step', 'step_duration_s'], 'Step duration');
        break;
      case 'spike':
        checkPositive(data.spike.base_rps, ['spike', 'base_rps'], 'Base RPS');
        checkPositive(data.spike.spike_rps, ['spike', 'spike_rps'], 'Spike RPS');
        checkNonNeg(data.spike.spike_at_s, ['spike', 'spike_at_s'], 'Spike start');
        checkPositive(data.spike.spike_duration_s, ['spike', 'spike_duration_s'], 'Spike duration');
        break;
      case 'breakpoint':
        checkPositive(data.breakpoint.start_rps, ['breakpoint', 'start_rps'], 'Start RPS');
        checkPositive(data.breakpoint.step_rps, ['breakpoint', 'step_rps'], 'Step RPS');
        checkPositive(
          data.breakpoint.step_duration_s,
          ['breakpoint', 'step_duration_s'],
          'Step duration',
        );
        if (
          !Number.isFinite(data.breakpoint.max_rps) ||
          data.breakpoint.max_rps < data.breakpoint.start_rps
        ) {
          ctx.addIssue({
            code: z.ZodIssueCode.custom,
            path: ['breakpoint', 'max_rps'],
            message: 'Max RPS must be >= Start RPS',
          });
        }
        if (data.thresholds.p95_ms <= 0 && data.thresholds.error_rate_pct <= 0) {
          ctx.addIssue({
            code: z.ZodIssueCode.custom,
            path: ['thresholds', 'p95_ms'],
            message: 'Set at least one threshold > 0 for breakpoint mode',
          });
        }
        break;
    }
  });

/**
 * Converts validated form values into the engine `POST /runs` payload.
 * @param {z.infer<typeof runFormSchema>} values
 */
export function toTargetConfig(values) {
  const headers = {};
  for (const row of values.target.headers ?? []) {
    const key = row.key.trim();
    if (key) headers[key] = row.value;
  }

  return {
    url: values.target.url.trim(),
    method: values.target.method,
    headers,
    body: BODY_METHODS.has(values.target.method) ? values.target.body : '',
    timeout_ms: Number(values.target.timeout_ms) || 5000,
    follow_redirects: values.target.follow_redirects ?? true,
    insecure_tls: Boolean(values.target.insecure_tls),
    http2: values.target.http2 ?? true,
    disable_keepalives: Boolean(values.target.disable_keepalives),
  };
}

/**
 * Converts validated form values into the engine `POST /runs` payload.
 * @param {z.infer<typeof runFormSchema>} values
 */
export function toRunConfig(values) {
  const parsedUrl = new URL(values.target.url.trim());
  const defaultName = `${values.target.method} ${parsedUrl.hostname}`;

  return {
    name: values.name.trim() || defaultName,
    target: toTargetConfig(values),
    pattern: {
      type: values.patternType,
      params: values[values.patternType],
    },
    duration_s: values.duration_s,
    warmup_s: values.warmup_s ?? 0,
    max_concurrency: values.max_concurrency,
    thresholds: values.thresholds,
    abort_on_error_rate_pct: values.abort_on_error_rate_pct ?? 0,
  };
}

/**
 * Converts an engine `RunConfig` (e.g. from `GET /runs/:id`) back into form values.
 * @param {Record<string, unknown>} config
 * @param {Record<string, unknown>} fallback
 */
export function fromRunConfig(config, fallback) {
  const headerEntries = config?.target?.headers ? Object.entries(config.target.headers) : [];
  const patternType = PATTERN_TYPES.includes(config?.pattern?.type)
    ? config.pattern.type
    : fallback.patternType;

  return {
    ...fallback,
    name: config?.name ?? fallback.name,
    target: {
      ...fallback.target,
      url: config?.target?.url ?? fallback.target.url,
      method: HTTP_METHODS.includes(config?.target?.method)
        ? config.target.method
        : fallback.target.method,
      headers: headerEntries.map(([key, value]) => ({ key, value: String(value ?? '') })),
      body: config?.target?.body ?? '',
      timeout_ms: config?.target?.timeout_ms ?? fallback.target.timeout_ms,
      follow_redirects: config?.target?.follow_redirects ?? fallback.target.follow_redirects,
      insecure_tls: config?.target?.insecure_tls ?? fallback.target.insecure_tls,
      http2: config?.target?.http2 ?? fallback.target.http2,
      disable_keepalives: config?.target?.disable_keepalives ?? fallback.target.disable_keepalives,
    },
    patternType,
    [patternType]: {
      ...fallback[patternType],
      ...(config?.pattern?.params ?? {}),
    },
    duration_s: config?.duration_s ?? fallback.duration_s,
    warmup_s: config?.warmup_s ?? fallback.warmup_s,
    max_concurrency: config?.max_concurrency ?? fallback.max_concurrency,
    thresholds: {
      ...fallback.thresholds,
      ...(config?.thresholds ?? {}),
    },
    abort_on_error_rate_pct: config?.abort_on_error_rate_pct ?? fallback.abort_on_error_rate_pct,
  };
}

/**
 * Checks whether a URL targets localhost or a private/link-local network address.
 * @param {string} urlString
 * @returns {boolean}
 */
export function isLocalOrPrivateHost(urlString) {
  let host;
  try {
    host = new URL(urlString).hostname.toLowerCase();
  } catch {
    return false;
  }

  if (host.startsWith('[') && host.endsWith(']')) {
    host = host.slice(1, -1);
  }

  if (host === 'localhost' || host.endsWith('.localhost') || host === '0.0.0.0' || host === '::1') {
    return true;
  }

  // Private or link-local IPv6 (fc00::/7, fe80::/10).
  if (host.includes(':')) {
    const first = host.split(':')[0];
    return /^f[cd]/i.test(first) || /^fe[89ab]/i.test(first);
  }

  const ipv4Match = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(host);
  if (!ipv4Match) return false;

  const octets = ipv4Match.slice(1).map(Number);
  if (octets.some((n) => n < 0 || n > 255)) return false;

  const [a, b] = octets;
  if (a === 127 || a === 10) return true;
  if (a === 172 && b >= 16 && b <= 31) return true;
  if (a === 192 && b === 168) return true;
  if (a === 169 && b === 254) return true;
  return false;
}
