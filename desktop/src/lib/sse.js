/**
 * Parses a text/event-stream ReadableStream and invokes `onEvent` per complete SSE frame.
 * @param {ReadableStream<Uint8Array>} body
 * @param {(ev: { event: string, data: string }) => void} onEvent
 * @returns {Promise<void>}
 */
export async function parseSseStream(body, onEvent) {
  const reader = body.getReader();
  const decoder = new TextDecoder('utf-8');
  let buffer = '';
  let eventName = 'message';
  let dataLines = [];

  const dispatch = () => {
    if (dataLines.length > 0) {
      onEvent({ event: eventName, data: dataLines.join('\n') });
    }
    eventName = 'message';
    dataLines = [];
  };

  const processLine = (rawLine) => {
    const line = rawLine.endsWith('\r') ? rawLine.slice(0, -1) : rawLine;
    if (line === '') {
      dispatch();
      return;
    }
    if (line.startsWith(':')) return; // keepalive comment
    if (line.startsWith('event:')) {
      eventName = line.slice(6).trim() || 'message';
      return;
    }
    if (line.startsWith('data:')) {
      const value = line.slice(5);
      dataLines.push(value.startsWith(' ') ? value.slice(1) : value);
    }
  };

  try {
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });

      let newlineIdx = buffer.indexOf('\n');
      while (newlineIdx !== -1) {
        processLine(buffer.slice(0, newlineIdx));
        buffer = buffer.slice(newlineIdx + 1);
        newlineIdx = buffer.indexOf('\n');
      }
    }

    buffer += decoder.decode();
    if (buffer.length > 0) {
      processLine(buffer);
    }
    dispatch();
  } finally {
    reader.releaseLock();
  }
}

function waitAbortable(ms, signal) {
  return new Promise((resolve) => {
    if (signal?.aborted) {
      resolve();
      return;
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', onAbort);
      resolve();
    }, ms);
    const onAbort = () => {
      clearTimeout(timer);
      resolve();
    };
    signal?.addEventListener('abort', onAbort, { once: true });
  });
}

/**
 * Connects to a run's SSE stream over `fetch` with automatic exponential-backoff reconnect.
 * Stops only when `done` or `error` arrives or `signal` is aborted.
 * @param {{
 *   openStream: (opts: { signal: AbortSignal }) => Promise<Response>,
 *   onEvent: (ev: { event: string, data: string }) => void,
 *   onOpen?: () => void,
 *   onDisconnect?: (error: unknown) => void,
 *   signal: AbortSignal,
 * }} options
 * @returns {Promise<void>}
 */
export async function connectRunSse({ openStream, onEvent, onOpen, onDisconnect, signal }) {
  let backoffMs = 1000;

  while (!signal.aborted) {
    let sawTerminal = false;
    try {
      const response = await openStream({ signal });
      if (!response.body) {
        throw new Error('SSE stream has no body');
      }
      backoffMs = 1000;
      onOpen?.();

      await parseSseStream(response.body, (ev) => {
        if (ev.event === 'done' || ev.event === 'error') {
          sawTerminal = true;
        }
        onEvent(ev);
      });

      if (sawTerminal || signal.aborted) {
        return;
      }
      onDisconnect?.(new Error('Stream closed unexpectedly'));
    } catch (error) {
      if (signal.aborted) return;
      onDisconnect?.(error);
    }

    await waitAbortable(backoffMs, signal);
    backoffMs = Math.min(8000, backoffMs * 2);
  }
}

