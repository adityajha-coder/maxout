import { ActivityIcon } from 'lucide-react';
import { Skeleton } from '@/components/ui/skeleton';
import { LiveCharts } from '@/features/live-run/LiveCharts';
import { StatRow } from '@/features/live-run/StatRow';
import { RUN_STATUS_META } from '@/lib/run-status';
import { cn } from '@/lib/utils';
import { useRunStreamStore } from '@/store/run-stream-store';

const RESULT_TABS = [
  { id: 'summary', label: 'Summary' },
  { id: 'charts', label: 'Charts' },
  { id: 'status-codes', label: 'Status codes' },
];

const LATENCY_FIELDS = [
  { key: 'min', label: 'Min' },
  { key: 'mean', label: 'Mean' },
  { key: 'p50', label: 'p50' },
  { key: 'p90', label: 'p90' },
  { key: 'p95', label: 'p95' },
  { key: 'p99', label: 'p99' },
  { key: 'max', label: 'Max' },
];

function formatBreachLine(breach) {
  if (!breach) return 'Reached max RPS without breaching thresholds';
  switch (breach.reason) {
    case 'p95_ms':
      return `Breached p95 latency at ${breach.at_rps} req/s (${breach.value} ms)`;
    case 'error_rate_pct':
      return `Breached error rate at ${breach.at_rps} req/s (${breach.value}%)`;
    case 'dropped_pct':
      return `Breached dropped limit at ${breach.at_rps} req/s (${breach.value}%)`;
    case 'target_unreachable':
      return `Target crashed or unreachable at ${breach.at_rps} req/s (connection refused)`;
    case 'safety_abort_error_rate':
      return `Safety aborted at ${breach.at_rps} req/s (${breach.value}% errors)`;
    default:
      return `Breached ${breach.reason} at ${breach.at_rps} req/s (${breach.value})`;
  }
}

function formatDurationText({ runId, run, status, summary, latestSnapshot }) {
  if (!runId) return '—';
  const targetSec = run?.config?.duration_s;
  const targetSuffix = targetSec ? ` / ${targetSec}s` : '';

  const isFinished = status === 'completed' || status === 'stopped' || status === 'failed';
  if (isFinished && summary?.started_at && summary?.finished_at) {
    const startMs = Date.parse(summary.started_at);
    const endMs = Date.parse(summary.finished_at);
    if (Number.isFinite(startMs) && Number.isFinite(endMs) && endMs >= startMs) {
      const elapsedSec = (endMs - startMs) / 1000;
      const formatted =
        elapsedSec >= 10 ? `${Math.round(elapsedSec)}s` : `${elapsedSec.toFixed(1)}s`;
      return `${formatted}${targetSuffix}`;
    }
  }

  if (latestSnapshot?.t_ms != null) {
    return `${Math.round(latestSnapshot.t_ms / 1000)}s${targetSuffix}`;
  }

  return targetSec ? `0s / ${targetSec}s` : '0s';
}

function statusBarColor(codeNumber) {
  if (codeNumber >= 500) return 'bg-destructive';
  if (codeNumber >= 400) return 'bg-warning';
  if (codeNumber >= 300) return 'bg-primary';
  return 'bg-success';
}

function SummaryContent({ run }) {
  const summary = useRunStreamStore((s) => s.summary);
  const latestSnapshot = useRunStreamStore((s) => s.latestSnapshot);
  const status = useRunStreamStore((s) => s.status);

  const isFinished = status === 'completed' || status === 'stopped' || status === 'failed';
  const latency = (isFinished && summary ? summary.latency_ms : latestSnapshot?.latency_ms) ?? null;
  const errorKinds =
    (isFinished && summary?.error_kinds ? summary.error_kinds : latestSnapshot?.error_kinds) ??
    null;
  const dropped = (isFinished && summary ? (summary.dropped ?? 0) : latestSnapshot?.dropped) ?? 0;
  const hasNetworkBreakdown =
    dropped > 0 ||
    (errorKinds &&
      (errorKinds.timeout > 0 ||
        errorKinds.connection > 0 ||
        errorKinds.dns > 0 ||
        errorKinds.other > 0));

  return (
    <div className="space-y-6">
      <StatRow />

      <div className="space-y-3">
        <h3 className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
          Latency percentiles
        </h3>
        <div className="grid grid-cols-2 gap-4 rounded-md border px-4 py-3 sm:grid-cols-4 lg:grid-cols-7">
          {LATENCY_FIELDS.map(({ key, label }) => {
            const val = latency?.[key];
            return (
              <div key={key} className="space-y-1">
                <div className="text-xs text-muted-foreground">{label}</div>
                <div className="text-sm font-semibold tabular-nums">
                  {val != null ? `${val.toFixed(1)} ms` : '—'}
                </div>
              </div>
            );
          })}
        </div>
      </div>

      {hasNetworkBreakdown && (
        <div className="space-y-3">
          <h3 className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
            Errors & dropped
          </h3>
          <div className="grid grid-cols-2 gap-4 rounded-md border px-4 py-3 sm:grid-cols-5">
            <div className="space-y-1">
              <div className="text-xs text-muted-foreground">Timeout</div>
              <div className="text-sm font-semibold tabular-nums">
                {(errorKinds?.timeout ?? 0).toLocaleString()}
              </div>
            </div>
            <div className="space-y-1">
              <div className="text-xs text-muted-foreground">Connection</div>
              <div className="text-sm font-semibold tabular-nums">
                {(errorKinds?.connection ?? 0).toLocaleString()}
              </div>
            </div>
            <div className="space-y-1">
              <div className="text-xs text-muted-foreground">DNS</div>
              <div className="text-sm font-semibold tabular-nums">
                {(errorKinds?.dns ?? 0).toLocaleString()}
              </div>
            </div>
            <div className="space-y-1">
              <div className="text-xs text-muted-foreground">Other</div>
              <div className="text-sm font-semibold tabular-nums">
                {(errorKinds?.other ?? 0).toLocaleString()}
              </div>
            </div>
            <div className="space-y-1">
              <div className="text-xs text-muted-foreground">Dropped</div>
              <div className="text-sm font-semibold tabular-nums">{dropped.toLocaleString()}</div>
            </div>
          </div>
        </div>
      )}

      {summary?.steps?.length > 0 && (
        <div className="space-y-3">
          <h3 className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
            Step capacity breakdown
          </h3>
          <div className="overflow-x-auto rounded-md border">
            <table className="w-full text-left text-xs">
              <thead className="border-b bg-muted/40 text-muted-foreground">
                <tr>
                  <th className="px-3 py-2 font-medium">Step</th>
                  <th className="px-3 py-2 font-medium">Target</th>
                  <th className="px-3 py-2 font-medium">Actual</th>
                  <th className="px-3 py-2 font-medium">p95 latency</th>
                  <th className="px-3 py-2 font-medium">Errors</th>
                  <th className="px-3 py-2 font-medium">Result</th>
                </tr>
              </thead>
              <tbody className="divide-y tabular-nums">
                {summary.steps.map((step) => (
                  <tr key={step.step}>
                    <td className="px-3 py-2 font-medium">#{step.step}</td>
                    <td className="px-3 py-2">{step.target_rps.toLocaleString()} req/s</td>
                    <td className="px-3 py-2">{step.actual_rps.toFixed(1)} req/s</td>
                    <td className="px-3 py-2">{step.p95_ms.toFixed(1)} ms</td>
                    <td className="px-3 py-2">{step.error_rate_pct.toFixed(2)}%</td>
                    <td
                      className={cn(
                        'px-3 py-2 font-medium capitalize',
                        step.status === 'passed'
                          ? 'text-success'
                          : step.status === 'breached'
                            ? 'text-destructive'
                            : 'text-muted-foreground',
                      )}
                    >
                      {step.status}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {!latency && (run?.status === 'pending' || status === 'running') && (
        <p className="text-xs text-muted-foreground">Waiting for first telemetry snapshot…</p>
      )}
    </div>
  );
}

function StatusCodesContent() {
  const summary = useRunStreamStore((s) => s.summary);
  const latestSnapshot = useRunStreamStore((s) => s.latestSnapshot);
  const status = useRunStreamStore((s) => s.status);

  const isFinished = status === 'completed' || status === 'stopped' || status === 'failed';
  const rawCounts =
    (isFinished && summary ? summary.status_codes : latestSnapshot?.status_codes) ?? {};

  const entries = Object.entries(rawCounts)
    .filter(([, count]) => count > 0)
    .sort(([a], [b]) => Number(a) - Number(b));

  const totalResponses = entries.reduce((sum, [, count]) => sum + count, 0);

  if (entries.length === 0) {
    return (
      <div className="flex min-h-[180px] items-center justify-center text-xs text-muted-foreground">
        No HTTP status codes recorded yet
      </div>
    );
  }

  return (
    <div className="max-w-2xl divide-y rounded-md border">
      {entries.map(([code, count]) => {
        const pct = totalResponses > 0 ? (count / totalResponses) * 100 : 0;
        const barClass = statusBarColor(Number(code));

        return (
          <div
            key={code}
            className="grid grid-cols-[64px_1fr_96px_64px] items-center gap-4 px-4 py-3 text-sm"
          >
            <span className="font-mono font-medium tabular-nums">{code}</span>
            <div className="h-2 overflow-hidden rounded-full bg-muted">
              <div
                className={cn('h-full rounded-full transition-[width] duration-200', barClass)}
                style={{ width: `${Math.max(2, pct)}%` }}
              />
            </div>
            <span className="text-right font-medium tabular-nums">{count.toLocaleString()}</span>
            <span className="text-right text-xs text-muted-foreground tabular-nums">
              {pct.toFixed(1)}%
            </span>
          </div>
        );
      })}
    </div>
  );
}

export function ResultsPanel({ runId, runQuery, activeTab, onTabChange }) {
  const status = useRunStreamStore((s) => s.status);
  const connectionState = useRunStreamStore((s) => s.connectionState);
  const currentStep = useRunStreamStore((s) => s.currentStep);
  const summary = useRunStreamStore((s) => s.summary);
  const latestSnapshot = useRunStreamStore((s) => s.latestSnapshot);
  const streamError = useRunStreamStore((s) => s.streamError);

  const run = runQuery?.data;
  const isActive = Boolean(
    runId && (status === 'pending' || status === 'running' || status === 'stopping'),
  );
  const isFinished = Boolean(
    runId && (status === 'completed' || status === 'stopped' || status === 'failed'),
  );
  const meta = RUN_STATUS_META[status] ?? RUN_STATUS_META.pending;

  const totalRequests = isFinished && summary ? summary.total : (latestSnapshot?.total ?? null);
  const durationText = formatDurationText({ runId, run, status, summary, latestSnapshot });

  const isBreakpoint = run?.config?.pattern?.type === 'breakpoint';
  const hasBreakpointResult = Boolean(
    isBreakpoint && summary && summary.max_sustainable_rps != null,
  );

  return (
    <section className="flex min-h-[260px] flex-1 flex-col bg-background">
      <div className="flex flex-wrap items-center justify-between gap-4 border-b px-6">
        <div role="tablist" aria-label="Results view" className="flex items-center gap-6">
          {RESULT_TABS.map((tab) => {
            const selected = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={selected}
                onClick={() => onTabChange(tab.id)}
                className={cn(
                  '-mb-px border-b-2 py-2.5 text-sm transition-colors',
                  selected
                    ? 'border-primary font-medium text-foreground'
                    : 'border-transparent text-muted-foreground hover:text-foreground',
                )}
              >
                {tab.label}
              </button>
            );
          })}
        </div>

        <div className="flex flex-wrap items-center gap-5 py-2 text-xs text-muted-foreground tabular-nums">
          <span className="inline-flex items-center gap-1.5">
            <span>Status:</span>
            {!runId ? (
              <span className="text-foreground">—</span>
            ) : runQuery?.isPending ? (
              <span className="text-foreground">Loading</span>
            ) : runQuery?.isError ? (
              <span className="text-destructive">Error</span>
            ) : (
              <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
                <span className={cn('h-2 w-2 rounded-full', meta.dot)} aria-hidden="true" />
                {meta.label}
                {isActive && connectionState === 'reconnecting' && (
                  <span className="font-normal text-warning">· Reconnecting…</span>
                )}
                {isActive && currentStep && (
                  <span className="font-normal text-muted-foreground">
                    · Step {currentStep.step} ({currentStep.target_rps} req/s)
                  </span>
                )}
              </span>
            )}
          </span>

          <span>
            Time: <span className="text-foreground">{durationText}</span>
          </span>

          <span>
            Requests:{' '}
            <span className="text-foreground">
              {runId && totalRequests != null ? totalRequests.toLocaleString() : '—'}
            </span>
          </span>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto px-6 py-5">
        {!runId ? (
          <div className="flex h-full min-h-[190px] flex-col items-center justify-center gap-2 text-muted-foreground">
            <ActivityIcon className="h-5 w-5" aria-hidden="true" />
            <p className="text-xs">Click Start test to see results</p>
          </div>
        ) : runQuery?.isPending ? (
          <div className="space-y-4">
            <Skeleton className="h-16 w-full" />
            <Skeleton className="h-36 w-full" />
          </div>
        ) : runQuery?.isError ? (
          <div className="flex min-h-[180px] items-center justify-center">
            <p role="status" className="text-sm text-destructive">
              {runQuery.error?.message ?? 'Run not found'}
            </p>
          </div>
        ) : (
          <div className="space-y-5">
            {status === 'failed' && streamError && (
              <div className="rounded-md border border-destructive/40 bg-destructive/5 px-4 py-3 text-sm text-destructive">
                {streamError}
              </div>
            )}

            {hasBreakpointResult && (
              <div className="space-y-1 rounded-md border bg-muted/40 px-5 py-4">
                <div className="flex flex-wrap items-baseline justify-between gap-4">
                  <div className="text-xl font-semibold tracking-tight tabular-nums">
                    Max sustainable load: ~{Math.round(summary.max_sustainable_rps)} req/s
                  </div>
                  {summary.peak_rps > 0 && (
                    <div className="text-xs text-muted-foreground tabular-nums">
                      Peak achieved: {Math.round(summary.peak_rps).toLocaleString()} req/s
                    </div>
                  )}
                </div>
                <p className="text-sm text-muted-foreground">{formatBreachLine(summary.breach)}</p>
              </div>
            )}

            {!hasBreakpointResult && summary?.breach && (
              <div className="rounded-md border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm text-destructive">
                {formatBreachLine(summary.breach)}
              </div>
            )}

            {!hasBreakpointResult && summary?.thresholds_passed === true && (
              <div className="rounded-md border px-4 py-2.5 text-xs font-medium text-success">
                Thresholds passed
              </div>
            )}

            {activeTab === 'summary' && <SummaryContent run={run} />}
            {activeTab === 'charts' && <LiveCharts />}
            {activeTab === 'status-codes' && <StatusCodesContent />}
          </div>
        )}
      </div>
    </section>
  );
}
