import { create } from 'zustand';
import { persist } from 'zustand/middleware';

/** Default form state so a user only needs to enter a URL to start. */
export const DEFAULT_RUN_FORM_VALUES = {
  name: '',
  target: {
    url: '',
    method: 'GET',
    headers: [],
    body: '',
    timeout_ms: 5000,
  },
  patternType: 'constant',
  constant: { rps: 100 },
  ramp: { start_rps: 10, end_rps: 500 },
  step: { start_rps: 50, step_rps: 50, step_duration_s: 10 },
  spike: { base_rps: 50, spike_rps: 500, spike_at_s: 20, spike_duration_s: 5 },
  breakpoint: { start_rps: 50, step_rps: 50, step_duration_s: 10, max_rps: 5000 },
  duration_s: 60,
  max_concurrency: 500,
  thresholds: { p95_ms: 500, error_rate_pct: 1 },
};

export const useConfigStore = create(
  persist(
    (set) => ({
      lastConfig: DEFAULT_RUN_FORM_VALUES,
      setLastConfig: (values) => set({ lastConfig: values }),
      applyTestDefaults: (defaults) =>
        set((state) => ({
          lastConfig: {
            ...state.lastConfig,
            ...defaults,
          },
        })),
      resetConfig: () => set({ lastConfig: DEFAULT_RUN_FORM_VALUES }),
    }),
    {
      name: 'maxout.last-config',
      merge: (persisted, current) => {
        if (!persisted || typeof persisted !== 'object' || !persisted.lastConfig) {
          return current;
        }
        const saved = persisted.lastConfig;
        return {
          ...current,
          lastConfig: {
            ...DEFAULT_RUN_FORM_VALUES,
            ...saved,
            target: { ...DEFAULT_RUN_FORM_VALUES.target, ...saved.target },
            constant: { ...DEFAULT_RUN_FORM_VALUES.constant, ...saved.constant },
            ramp: { ...DEFAULT_RUN_FORM_VALUES.ramp, ...saved.ramp },
            step: { ...DEFAULT_RUN_FORM_VALUES.step, ...saved.step },
            spike: { ...DEFAULT_RUN_FORM_VALUES.spike, ...saved.spike },
            breakpoint: { ...DEFAULT_RUN_FORM_VALUES.breakpoint, ...saved.breakpoint },
            thresholds: { ...DEFAULT_RUN_FORM_VALUES.thresholds, ...saved.thresholds },
          },
        };
      },
    },
  ),
);
