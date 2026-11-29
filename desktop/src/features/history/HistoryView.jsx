import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { MoreHorizontalIcon, PlusIcon } from 'lucide-react';
import { useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { toast } from 'sonner';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { Skeleton } from '@/components/ui/skeleton';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import { api } from '@/lib/api-client';
import { RUN_STATUS_META } from '@/lib/run-status';
import { cn, formatDateTime } from '@/lib/utils';

const PATTERN_LABELS = {
  constant: 'Constant',
  ramp: 'Ramp',
  step: 'Step',
  spike: 'Spike',
  breakpoint: 'Breakpoint',
};

function formatMetric(value, suffix = '') {
  if (typeof value !== 'number' || value <= 0) return '—';
  return `${value.toFixed(1)}${suffix}`;
}

export function HistoryView() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [deleteTarget, setDeleteTarget] = useState(null);

  const runsQuery = useQuery({
    queryKey: ['runs'],
    queryFn: ({ signal }) => api.listRuns({ signal }),
  });

  const deleteMutation = useMutation({
    mutationFn: (id) => api.stopOrDeleteRun(id),
    onSuccess: () => {
      setDeleteTarget(null);
      queryClient.invalidateQueries({ queryKey: ['runs'] });
    },
    onError: (error) => {
      setDeleteTarget(null);
      toast.error(error?.message ?? 'Failed to delete run');
    },
  });

  if (runsQuery.isPending) {
    return (
      <div className="mx-auto w-full max-w-5xl space-y-3 px-6 py-8" aria-busy="true">
        <Skeleton className="h-10 w-full" />
        <Skeleton className="h-12 w-full" />
        <Skeleton className="h-12 w-full" />
        <Skeleton className="h-12 w-full" />
      </div>
    );
  }

  if (runsQuery.isError) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-4 p-6">
        <p role="status" className="text-sm">
          {runsQuery.error?.message ?? 'Failed to load runs'}
        </p>
        <Button onClick={() => runsQuery.refetch()} disabled={runsQuery.isFetching}>
          Retry
        </Button>
      </div>
    );
  }

  const runs = runsQuery.data;
  if (runs.length === 0) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-4 p-6">
        <p className="text-sm text-muted-foreground">No runs yet</p>
        <Button asChild>
          <Link to="/">
            <PlusIcon className="h-4 w-4" aria-hidden="true" />
            New Test
          </Link>
        </Button>
      </div>
    );
  }

  const openRun = (id) => navigate(`/runs/${encodeURIComponent(id)}`);

  return (
    <div className="mx-auto w-full max-w-5xl px-6 py-8">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead>Target</TableHead>
            <TableHead>Pattern</TableHead>
            <TableHead>Date</TableHead>
            <TableHead className="text-right">RPS</TableHead>
            <TableHead className="text-right">p95</TableHead>
            <TableHead>Status</TableHead>
            <TableHead className="w-10" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {runs.map((run) => {
            const meta = RUN_STATUS_META[run.status] ?? RUN_STATUS_META.pending;
            const patternLabel = PATTERN_LABELS[run.pattern] ?? run.pattern ?? '—';

            return (
              <TableRow
                key={run.id}
                tabIndex={0}
                className="cursor-pointer focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
                onClick={() => openRun(run.id)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ' ') {
                    e.preventDefault();
                    openRun(run.id);
                  }
                }}
              >
                <TableCell className="max-w-[180px] truncate font-medium">{run.name}</TableCell>
                <TableCell className="max-w-[220px] truncate text-muted-foreground">
                  {run.target_url ?? '—'}
                </TableCell>
                <TableCell>{patternLabel}</TableCell>
                <TableCell className="whitespace-nowrap text-muted-foreground tabular-nums">
                  {formatDateTime(run.started_at)}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatMetric(run.avg_rps)}
                </TableCell>
                <TableCell className="text-right tabular-nums">
                  {formatMetric(run.p95_ms, ' ms')}
                </TableCell>
                <TableCell>
                  <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-xs">
                    <span className={cn('h-2 w-2 rounded-full', meta.dot)} aria-hidden="true" />
                    {meta.label}
                  </span>
                </TableCell>
                <TableCell onClick={(e) => e.stopPropagation()}>
                  <DropdownMenu>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <DropdownMenuTrigger asChild>
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8"
                            aria-label="Run actions"
                          >
                            <MoreHorizontalIcon className="h-4 w-4" aria-hidden="true" />
                          </Button>
                        </DropdownMenuTrigger>
                      </TooltipTrigger>
                      <TooltipContent>Actions</TooltipContent>
                    </Tooltip>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem onSelect={() => openRun(run.id)}>Open</DropdownMenuItem>
                      <DropdownMenuItem
                        className="text-destructive focus:text-destructive"
                        onSelect={() => setDeleteTarget(run)}
                      >
                        {run.status === 'running' || run.status === 'pending' ? 'Stop' : 'Delete'}
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>

      <AlertDialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null);
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {deleteTarget?.status === 'running' || deleteTarget?.status === 'pending'
                ? 'Stop running test?'
                : 'Delete run?'}
            </AlertDialogTitle>
          </AlertDialogHeader>
          <p className="text-sm text-muted-foreground">{deleteTarget?.name}</p>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deleteMutation.isPending}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              disabled={deleteMutation.isPending}
              onClick={() => {
                if (deleteTarget) deleteMutation.mutate(deleteTarget.id);
              }}
            >
              {deleteTarget?.status === 'running' || deleteTarget?.status === 'pending'
                ? 'Stop'
                : 'Delete'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}

