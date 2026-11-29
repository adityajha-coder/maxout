import { engineInfoSchema, tauriEngineInfoSchema } from './schemas';

let cached = null;

/**
 * Whether the UI is running inside the Tauri shell.
 * @returns {boolean}
 */
export function isTauri() {
  return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window;
}

async function resolveEngineInfo() {
  if (isTauri()) {
    const { invoke } = await import('@tauri-apps/api/core');
    const { port, token } = tauriEngineInfoSchema.parse(await invoke('get_engine_info'));
    return { baseUrl: `http://127.0.0.1:${port}`, token };
  }

  // Browser fallback: values come from the Vite environment.
  const info = engineInfoSchema.parse({
    baseUrl: import.meta.env.VITE_ENGINE_URL,
    token: import.meta.env.VITE_ENGINE_TOKEN,
  });
  return { ...info, baseUrl: info.baseUrl.replace(/\/+$/, '') };
}

/**
 * Resolves the engine base URL and token. The result is cached until
 * `resetEngineInfo` is called; failures are never cached.
 * @returns {Promise<{ baseUrl: string, token: string }>}
 */
export function getEngineInfo() {
  cached ??= resolveEngineInfo().catch((error) => {
    cached = null;
    throw error;
  });
  return cached;
}

/**
 * Forgets the cached engine location, e.g. after the engine restarts on a new port.
 * @returns {void}
 */
export function resetEngineInfo() {
  cached = null;
}
