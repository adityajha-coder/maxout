import { useRunStreamStore } from '@/store/run-stream-store';

function StatCell({ label, value }) {
  return (
    <div className="space-y-1 py-2">
      <div className="text-xs text-muted-foreground">{label}</div>
      <div className="text-xl font-semibold tracking-tight tabular-nums">{value}</div>
    </div>
  );
}

export function StatRow() {
  const snap = useRunStreamStore((s) => s.latestSnapshot);
  const summary = useRunStreamStore((s) => s.summary);
  const status = useRunStreamStore((s) => s.status);

  const isFinished = status === 'completed' || status === 'stopped' || status === 'failed';

  const actualRps = isFinished && summary ? summary.avg_rps : (snap?.actual_rps ?? 0);
  const p95 = isFinished && summary ? summary.latency_ms.p95 : (snap?.latency_ms.p95 ?? 0);
  const total = isFinished && summary ? summary.total : (snap?.total ?? 0);
  const errorRate =
    isFinished && summary
      ? summary.total > 0
        ? (summary.errors / summary.total) * 100
        : 0
      : (snap?.error_rate_pct ?? 0);
  const activeWorkers = isFinished ? 0 : (snap?.active_workers ?? 0);

  return (
    <div className="grid grid-cols-2 gap-x-6 gap-y-2 border-y py-3 sm:grid-cols-5">
      <StatCell label={isFinished ? 'Avg RPS' : 'Actual RPS'} value={actualRps.toFixed(1)} />
      <StatCell label="p95 latency" value={`${p95.toFixed(1)} ms`} />
      <StatCell label="Error rate" value={`${errorRate.toFixed(2)}%`} />
      <StatCell label="Active workers" value={String(activeWorkers)} />
      <StatCell label="Total requests" value={total.toLocaleString()} />
    </div>
  );
}

