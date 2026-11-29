import { useMutation } from '@tanstack/react-query';
import { Loader2Icon, RotateCcwIcon } from 'lucide-react';
import { Link, useNavigate, useParams } from 'react-router';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { api } from '@/lib/api-client';
import { cn } from '@/lib/utils';
import { useRunStreamStore } from '@/store/run-stream-store';
import { LiveCharts } from './LiveCharts';
import { StatRow } from './StatRow';
import { StopRunDialog } from './StopRunDialog';
import { useRunStream } from './useRunStream';

const STATUS_META = {
  pending: { label: 'Pending', dot: 'bg-muted-foreground' },
  running: { label: 'Running', dot: 'bg-primary' },
  stopping: { label: 'Stopping', dot: 'bg-warning' },
  completed: { label: 'Completed', dot: 'bg-success' },
  stopped: { label: 'Stopped', dot: 'bg-muted-foreground' },
  failed: { label: 'Failed', dot: 'bg-destructive' },
};

function formatBreachLine(breach) {
  if (!breach) return 'Reached max RPS without breaching thresholds';
  switch (breach.reason) {
    case 'p95_ms':
      return `Breached p95 latency at ${breach.at_rps} req/s (${breach.value} ms)`;
    case 'error_rate_pct':
      return `Breached error rate at ${breach.at_rps} req/s (${breach.value}%)`;
    case 'dropped_pct':
      return `Breached dropped limit at ${breach.at_rps} req/s (${breach.value}%)`;
    default:
      return `Breached ${breach.reason} at ${breach.at_rps} req/s (${breach.value})`;
  }
}

export function LiveRunView() {
  const { id } = useParams();
  const navigate = useNavigate();
  const { runQuery, stopMutation } = useRunStream(id);

  const status = useRunStreamStore((s) => s.status);
  const connectionState = useRunStreamStore((s) => s.connectionState);
  const currentStep = useRunStreamStore((s) => s.currentStep);
  const summary = useRunStreamStore((s) => s.summary);
  const streamError = useRunStreamStore((s) => s.streamError);

  const runAgainMutation = useMutation({
    mutationFn: () => api.createRun(runQuery.data.config),
    onSuccess: ({ id: nextId }) => {
      navigate(`/runs/${encodeURIComponent(nextId)}`);
    },
    onError: (error) => {
      toast.error(error?.message ?? 'Failed to start run');
    },
  });

  if (runQuery.isPending) {
    return (
      <div className="mx-auto w-full max-w-4xl space-y-6 px-6 py-8">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-16 w-full" />
        <Skeleton className="h-48 w-full" />
        <Skeleton className="h-48 w-full" />
      </div>
    );
  }

  if (runQuery.isError) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-4 p-6">
        <p role="status" className="text-sm">
          {runQuery.error?.message ?? 'Run not found'}
        </p>
        <Button asChild variant="outline">
          <Link to="/">New Test</Link>
        </Button>
      </div>
    );
  }

  const run = runQuery.data;
  const isActive = status === 'pending' || status === 'running' || status === 'stopping';
  const meta = STATUS_META[status] ?? STATUS_META.pending;
  const isBreakpoint = run.config.pattern.type === 'breakpoint';
  const hasBreakpointResult = isBreakpoint && summary && summary.max_sustainable_rps != null;

  return (
    <div className="mx-auto w-full max-w-4xl space-y-6 px-6 py-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="min-w-0 space-y-1">
          <div className="flex items-center gap-3">
            <h2 className="truncate text-lg font-semibold tracking-tight">{run.config.name}</h2>
            <span className="inline-flex items-center gap-1.5 text-xs font-medium text-foreground">
              <span className={cn('h-2 w-2 rounded-full', meta.dot)} aria-hidden="true" />
              {meta.label}
            </span>
            {isActive && connectionState === 'reconnecting' && (
              <span className="text-xs text-warning">Reconnecting…</span>
            )}
            {isActive && currentStep && (
              <span className="text-xs text-muted-foreground tabular-nums">
                Step {currentStep.step} · {currentStep.target_rps} req/s
              </span>
            )}
          </div>
          <p className="truncate text-xs text-muted-foreground">
            {run.config.target.method} {run.config.target.url}
          </p>
        </div>

        <div className="flex items-center gap-2">
          {isActive ? (
            <StopRunDialog
              status={status}
              isPending={stopMutation.isPending}
              onConfirm={() => stopMutation.mutate()}
            />
          ) : (
            <Button
              type="button"
              onClick={() => runAgainMutation.mutate()}
              disabled={runAgainMutation.isPending}
            >
              {runAgainMutation.isPending ? (
                <Loader2Icon className="animate-spin" aria-hidden="true" />
              ) : (
                <RotateCcwIcon className="h-4 w-4" aria-hidden="true" />
              )}
              Run Again
            </Button>
          )}
        </div>
      </div>

      {status === 'failed' && streamError && (
        <div className="rounded-md border border-destructive/40 bg-destructive/5 px-4 py-3 text-sm text-destructive">
          {streamError}
        </div>
      )}

      {hasBreakpointResult && (
        <div className="space-y-1 rounded-md border bg-muted/40 px-5 py-4">
          <div className="text-2xl font-semibold tracking-tight tabular-nums">
            Max sustainable load: ~{Math.round(summary.max_sustainable_rps)} req/s
          </div>
          <p className="text-sm text-muted-foreground">{formatBreachLine(summary.breach)}</p>
        </div>
      )}

      <StatRow />

      <LiveCharts />
    </div>
  );
}

