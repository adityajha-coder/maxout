/**
 * MOCK ENGINE, development only.
 * Active when VITE_ENGINE_MOCK=true (`pnpm dev:mock`). It stands in for `fetch`
 * so the real client in api-client.js stays untouched. Delete once unneeded.
 */

const json = (body, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

const mockRuns = new Map();
let mockCounter = 0;

function makeSnapshot(tMs, targetRps, total, errors) {
  return {
    t_ms: tMs,
    target_rps: targetRps,
    actual_rps: Number((targetRps * (0.96 + Math.random() * 0.05)).toFixed(1)),
    active_workers: Math.max(1, Math.round(targetRps / 25)),
    dropped: 0,
    total,
    errors,
    error_rate_pct: total > 0 ? Number(((errors / total) * 100).toFixed(2)) : 0,
    latency_ms: {
      min: 3,
      mean: 18.4,
      p50: 14,
      p90: 32,
      p95: 44 + Math.round(Math.random() * 8),
      p99: 78 + Math.round(Math.random() * 15),
      max: 130,
    },
    status_codes: { 200: total - errors, ...(errors > 0 ? { 500: errors } : {}) },
    error_kinds: { timeout: 0, connection: 0, dns: 0, other: 0 },
  };
}

function buildMockSummary(run) {
  const isBp = run.config.pattern.type === 'breakpoint';
  const total = run.series.at(-1)?.total ?? 0;
  const errors = run.series.at(-1)?.errors ?? 0;
  return {
    run_id: run.id,
    status: run.status,
    started_at: run.startedAt,
    finished_at: new Date().toISOString(),
    total,
    errors,
    avg_rps: run.config.pattern.params.rps ?? run.config.pattern.params.start_rps ?? 100,
    latency_ms: { min: 3, mean: 18.4, p50: 14, p90: 32, p95: 46, p99: 84, max: 130 },
    status_codes: { 200: total - errors, ...(errors > 0 ? { 500: errors } : {}) },
    ...(isBp
      ? {
          max_sustainable_rps: 250,
          breach: { reason: 'p95_ms', at_rps: 300, value: 540 },
        }
      : {}),
    series: run.series,
  };
}

function streamResponse(run, signal) {
  const encoder = new TextEncoder();
  let timer = null;

  const stream = new ReadableStream({
    start(controller) {
      const send = (event, data) => {
        controller.enqueue(encoder.encode(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`));
      };

      let tick = 0;
      const baseRps =
        run.config.pattern.params.rps ??
        run.config.pattern.params.start_rps ??
        run.config.pattern.params.base_rps ??
        100;
      let total = 0;
      let errors = 0;

      timer = setInterval(() => {
        if (signal?.aborted) {
          clearInterval(timer);
          controller.close();
          return;
        }
        if (run.stopped) {
          clearInterval(timer);
          run.status = 'stopped';
          run.summary = buildMockSummary(run);
          send('done', run.summary);
          controller.close();
          return;
        }

        tick += 1;
        if (run.config.pattern.type === 'breakpoint' && tick % 4 === 1) {
          const step = Math.floor(tick / 4) + 1;
          send('step', { step, target_rps: baseRps + (step - 1) * 50 });
        }

        const rps =
          run.config.pattern.type === 'breakpoint' ? baseRps + Math.floor(tick / 4) * 50 : baseRps;
        total += Math.round(rps * 0.5);
        if (tick % 6 === 0) errors += 1;
        const snap = makeSnapshot(tick * 500, rps, total, errors);
        run.series.push(snap);
        send('snapshot', snap);

        if (tick >= 12) {
          clearInterval(timer);
          run.status = 'completed';
          run.summary = buildMockSummary(run);
          send('done', run.summary);
          controller.close();
        }
      }, 500);
    },
    cancel() {
      if (timer) clearInterval(timer);
    },
  });

  return new Response(stream, {
    status: 200,
    headers: { 'Content-Type': 'text/event-stream' },
  });
}

/**
 * Fake `fetch` covering the endpoints the current phase calls.
 * @param {string} url
 * @param {RequestInit} [init]
 * @returns {Promise<Response>}
 */
export async function mockFetch(url, init = {}) {
  const { pathname } = new URL(url);
  const method = init.method ?? 'GET';

  if (method === 'GET' && pathname === '/health') {
    return json({ status: 'ok', version: '0.0.0-mock' });
  }
  if (method === 'GET' && pathname === '/runs') {
    return json(
      Array.from(mockRuns.values())
        .reverse()
        .map((r) => ({
          id: r.id,
          name: r.config.name,
          status: r.status,
          target_url: r.config.target.url,
          pattern: r.config.pattern.type,
          started_at: r.startedAt,
          finished_at: r.summary?.finished_at ?? null,
          avg_rps: r.summary?.avg_rps ?? 0,
          p95_ms: r.summary?.latency_ms?.p95 ?? 0,
        })),
    );
  }
  if (method === 'POST' && pathname === '/runs') {
    mockCounter += 1;
    const id = `mock-run-${mockCounter}`;
    const config = JSON.parse(init.body);
    mockRuns.set(id, {
      id,
      status: 'running',
      config,
      startedAt: new Date().toISOString(),
      series: [],
      summary: null,
      stopped: false,
    });
    return json({ id }, 201);
  }

  const streamMatch = /^\/runs\/([^/]+)\/stream$/.exec(pathname);
  if (method === 'GET' && streamMatch) {
    const run = mockRuns.get(decodeURIComponent(streamMatch[1]));
    if (!run) return json({ error: { code: 'not_found', message: 'Run not found' } }, 404);
    return streamResponse(run, init.signal);
  }

  const runMatch = /^\/runs\/([^/]+)$/.exec(pathname);
  if (runMatch) {
    const id = decodeURIComponent(runMatch[1]);
    const run = mockRuns.get(id);
    if (!run) return json({ error: { code: 'not_found', message: 'Run not found' } }, 404);
    if (method === 'GET') {
      return json({ id: run.id, status: run.status, config: run.config, summary: run.summary });
    }
    if (method === 'DELETE') {
      if (run.status === 'running') {
        run.stopped = true;
        return json({ id, status: 'stopped' });
      }
      mockRuns.delete(id);
      return new Response(null, { status: 204 });
    }
  }

  return json({ error: { code: 'not_found', message: 'Not available in the mock engine' } }, 404);
}
