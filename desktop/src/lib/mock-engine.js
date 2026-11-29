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

let mockCounter = 0;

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
    return json([]);
  }
  if (method === 'POST' && pathname === '/runs') {
    mockCounter += 1;
    return json({ id: `mock-run-${mockCounter}` }, 201);
  }
  return json({ error: { code: 'not_found', message: 'Not available in the mock engine' } }, 404);
}
