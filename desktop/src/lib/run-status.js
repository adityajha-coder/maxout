/** Shared plain-text + dot presentation metadata for run statuses. */
export const RUN_STATUS_META = {
  pending: { label: 'Pending', dot: 'bg-muted-foreground' },
  running: { label: 'Running', dot: 'bg-primary' },
  stopping: { label: 'Stopping', dot: 'bg-warning' },
  completed: { label: 'Completed', dot: 'bg-success' },
  stopped: { label: 'Stopped', dot: 'bg-muted-foreground' },
  failed: { label: 'Failed', dot: 'bg-destructive' },
};

