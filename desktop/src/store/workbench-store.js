import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import { useSettingsStore } from './settings-store';

// Default form state
export const DEFAULT_RUN_FORM_VALUES = {
  name: '',
  target: {
    url: '',
    method: 'GET',
    headers: [],
    body: '',
    timeout_ms: 5000,
    follow_redirects: true,
    insecure_tls: false,
    http2: true,
    disable_keepalives: false,
  },
  patternType: 'constant',
  constant: { rps: 100 },
  ramp: { start_rps: 10, end_rps: 500 },
  step: { start_rps: 50, step_rps: 50, step_duration_s: 10 },
  spike: { base_rps: 50, spike_rps: 500, spike_at_s: 20, spike_duration_s: 5 },
  breakpoint: { start_rps: 50, step_rps: 50, step_duration_s: 10, max_rps: 5000 },
  duration_s: 60,
  warmup_s: 0,
  max_concurrency: 500,
  thresholds: { p95_ms: 500, error_rate_pct: 1 },
  abort_on_error_rate_pct: 0,
};

function nextTabId() {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return `tab-${crypto.randomUUID().slice(0, 8)}`;
  }
  return `tab-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
}

function buildDefaultConfig() {
  const { defaultDurationS, defaultMaxConcurrency } = useSettingsStore.getState();
  return {
    ...DEFAULT_RUN_FORM_VALUES,
    duration_s: defaultDurationS ?? DEFAULT_RUN_FORM_VALUES.duration_s,
    max_concurrency: defaultMaxConcurrency ?? DEFAULT_RUN_FORM_VALUES.max_concurrency,
  };
}

function createDraftTab(config) {
  return {
    id: nextTabId(),
    config: config ?? buildDefaultConfig(),
    runId: null,
    saved: false,
    resultsTab: 'summary',
  };
}

export function getTabDisplayName(tab) {
  const explicitName = tab?.config?.name?.trim();
  if (explicitName) {
    return explicitName;
  }
  const url = tab?.config?.target?.url?.trim();
  if (url) {
    try {
      return new URL(url).hostname;
    } catch {
      return url;
    }
  }
  return 'Untitled test';
}

const initialTab = {
  id: 'tab-default',
  config: DEFAULT_RUN_FORM_VALUES,
  runId: null,
  saved: false,
  resultsTab: 'summary',
};

export const useWorkbenchStore = create(
  persist(
    (set, get) => ({
      tabs: [initialTab],
      activeTabId: initialTab.id,

      selectTab: (tabId) => set({ activeTabId: tabId }),

      addTab: (config) => {
        const next = createDraftTab(config);
        set((state) => ({
          tabs: [...state.tabs, next],
          activeTabId: next.id,
        }));
        return next;
      },

      closeTab: (tabId) => {
        const state = get();
        const index = state.tabs.findIndex((t) => t.id === tabId);
        if (index === -1) return null;

        const remaining = state.tabs.filter((t) => t.id !== tabId);
        if (remaining.length === 0) {
          const replacement = createDraftTab();
          set({ tabs: [replacement], activeTabId: replacement.id });
          return replacement;
        }

        let nextActiveId = state.activeTabId;
        if (state.activeTabId === tabId) {
          const fallback = remaining[Math.min(index, remaining.length - 1)];
          nextActiveId = fallback.id;
        }

        set({ tabs: remaining, activeTabId: nextActiveId });
        return remaining.find((t) => t.id === nextActiveId) ?? remaining[0];
      },

      updateTabConfig: (tabId, config) =>
        set((state) => ({
          tabs: state.tabs.map((tab) =>
            tab.id === tabId ? { ...tab, config, saved: false } : tab,
          ),
        })),

      saveTab: (tabId, config) =>
        set((state) => ({
          tabs: state.tabs.map((tab) => (tab.id === tabId ? { ...tab, config, saved: true } : tab)),
        })),

      bindTabToRun: (tabId, runId, config) =>
        set((state) => ({
          tabs: state.tabs.map((tab) =>
            tab.id === tabId ? { ...tab, runId, config: config ?? tab.config } : tab,
          ),
          activeTabId: tabId,
        })),

      openRunInTab: (runId, config) => {
        const state = get();
        const existing = state.tabs.find((t) => t.runId === runId);
        if (existing) {
          set((prev) => ({
            tabs: prev.tabs.map((tab) =>
              tab.id === existing.id && config ? { ...tab, config } : tab,
            ),
            activeTabId: existing.id,
          }));
          return existing;
        }

        const active = state.tabs.find((t) => t.id === state.activeTabId);
        if (
          active &&
          !active.runId &&
          !active.saved &&
          !active.config?.name?.trim() &&
          !active.config?.target?.url?.trim()
        ) {
          set((prev) => ({
            tabs: prev.tabs.map((tab) =>
              tab.id === active.id ? { ...tab, runId, config: config ?? tab.config } : tab,
            ),
            activeTabId: active.id,
          }));
          return active;
        }

        const next = {
          id: nextTabId(),
          config: config ?? buildDefaultConfig(),
          runId,
          saved: false,
          resultsTab: 'summary',
        };
        set((prev) => ({
          tabs: [...prev.tabs, next],
          activeTabId: next.id,
        }));
        return next;
      },

      setTabResultsTab: (tabId, resultsTab) =>
        set((state) => ({
          tabs: state.tabs.map((tab) => (tab.id === tabId ? { ...tab, resultsTab } : tab)),
        })),

      applyTestDefaults: (defaults) =>
        set((state) => ({
          tabs: state.tabs.map((tab) =>
            !tab.runId &&
            !tab.saved &&
            !tab.config?.name?.trim() &&
            !tab.config?.target?.url?.trim()
              ? { ...tab, config: { ...tab.config, ...defaults } }
              : tab,
          ),
        })),

      ensureDraftTab: () => {
        const state = get();
        const active = state.tabs.find((t) => t.id === state.activeTabId);
        if (active && !active.runId) {
          return active;
        }
        const existingDraft = state.tabs.find((t) => !t.runId);
        if (existingDraft) {
          set({ activeTabId: existingDraft.id });
          return existingDraft;
        }
        const created = createDraftTab();
        set((prev) => ({
          tabs: [...prev.tabs, created],
          activeTabId: created.id,
        }));
        return created;
      },
    }),
    {
      name: 'maxout.workbench',
      partialize: (state) => ({
        tabs: state.tabs,
        activeTabId: state.activeTabId,
      }),
      merge: (persisted, current) => {
        if (!persisted || typeof persisted !== 'object' || !Array.isArray(persisted.tabs)) {
          return current;
        }
        const normalizedTabs = persisted.tabs.map((tab) => ({
          ...tab,
          config: {
            ...DEFAULT_RUN_FORM_VALUES,
            ...tab.config,
            target: {
              ...DEFAULT_RUN_FORM_VALUES.target,
              ...(tab.config?.target ?? {}),
            },
            thresholds: {
              ...DEFAULT_RUN_FORM_VALUES.thresholds,
              ...(tab.config?.thresholds ?? {}),
            },
          },
        }));
        return {
          ...current,
          tabs: normalizedTabs.length > 0 ? normalizedTabs : current.tabs,
          activeTabId: persisted.activeTabId ?? current.activeTabId,
        };
      },
    },
  ),
);
