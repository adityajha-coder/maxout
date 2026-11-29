import { create } from 'zustand';

/** Bounded ring buffer size: 5 minutes at 500ms snapshot intervals. */
export const MAX_SNAPSHOT_POINTS = 600;

function emptySeries() {
  return {
    tSec: [],
    targetRps: [],
    actualRps: [],
    p50: [],
    p95: [],
    p99: [],
    errorRate: [],
  };
}

function pushPoint(series, snap, limit = MAX_SNAPSHOT_POINTS) {
  series.tSec.push(snap.t_ms / 1000);
  series.targetRps.push(snap.target_rps);
  series.actualRps.push(snap.actual_rps);
  series.p50.push(snap.latency_ms.p50);
  series.p95.push(snap.latency_ms.p95);
  series.p99.push(snap.latency_ms.p99);
  series.errorRate.push(snap.error_rate_pct);

  if (limit > 0 && series.tSec.length > limit) {
    series.tSec.shift();
    series.targetRps.shift();
    series.actualRps.shift();
    series.p50.shift();
    series.p95.shift();
    series.p99.shift();
    series.errorRate.shift();
  }
}

export const useRunStreamStore = create((set, get) => ({
  runId: null,
  status: 'pending',
  connectionState: 'connecting',
  currentStep: null,
  latestSnapshot: null,
  summary: null,
  streamError: null,
  series: emptySeries(),
  seq: 0,

  initRun: (runId, status = 'running') =>
    set({
      runId,
      status,
      connectionState: status === 'running' || status === 'pending' ? 'connecting' : 'closed',
      currentStep: null,
      latestSnapshot: null,
      summary: null,
      streamError: null,
      series: emptySeries(),
      seq: 0,
    }),

  setConnectionState: (connectionState) => set({ connectionState }),

  setStopping: () => set({ status: 'stopping' }),

  setStopped: () => set({ status: 'stopped', connectionState: 'closed' }),

  setStep: (stepEvent) => set({ currentStep: stepEvent }),

  pushSnapshot: (snap) => {
    const series = get().series;
    pushPoint(series, snap, MAX_SNAPSHOT_POINTS);
    set((state) => ({
      latestSnapshot: snap,
      seq: state.seq + 1,
    }));
  },

  finishRun: (summary) => {
    const current = get();
    const series = current.series;
    // If joining late with no live snapshots buffered yet, load the summary's series.
    if (series.tSec.length === 0 && summary.series?.length) {
      for (const snap of summary.series) {
        pushPoint(series, snap, 0);
      }
    }
    const lastSnap =
      current.latestSnapshot ??
      (summary.series?.length ? summary.series[summary.series.length - 1] : null);

    set((state) => ({
      status: summary.status,
      connectionState: 'closed',
      summary,
      latestSnapshot: lastSnap,
      seq: state.seq + 1,
    }));
  },

  failRun: (message) =>
    set({
      status: 'failed',
      connectionState: 'closed',
      streamError: message,
    }),
}));

