import { create } from 'zustand';
import { persist } from 'zustand/middleware';

export const DEFAULT_SETTINGS = {
  reduceMotion: false,
  confirmStop: true,
  warnExternalHost: true,
  defaultDurationS: 60,
  defaultMaxConcurrency: 500,
};

/**
 * Syncs the reduced-motion preference onto the root element so global CSS rules apply immediately.
 * @param {boolean} enabled
 */
export function applyReduceMotion(enabled) {
  if (typeof document === 'undefined') {
    return;
  }
  if (enabled) {
    document.documentElement.dataset.reduceMotion = 'true';
  } else {
    delete document.documentElement.dataset.reduceMotion;
  }
}

export const useSettingsStore = create(
  persist(
    (set) => ({
      ...DEFAULT_SETTINGS,
      setReduceMotion: (reduceMotion) => {
        const next = Boolean(reduceMotion);
        applyReduceMotion(next);
        set({ reduceMotion: next });
      },
      setConfirmStop: (confirmStop) => set({ confirmStop: Boolean(confirmStop) }),
      setWarnExternalHost: (warnExternalHost) =>
        set({ warnExternalHost: Boolean(warnExternalHost) }),
      setDefaultDurationS: (defaultDurationS) => set({ defaultDurationS }),
      setDefaultMaxConcurrency: (defaultMaxConcurrency) => set({ defaultMaxConcurrency }),
    }),
    {
      name: 'maxout.settings',
      onRehydrateStorage: () => (state) => {
        applyReduceMotion(Boolean(state?.reduceMotion));
      },
    },
  ),
);
