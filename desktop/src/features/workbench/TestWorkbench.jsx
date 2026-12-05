import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Loader2Icon, PlusIcon, XIcon } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { useNavigate } from 'react-router';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form';
import { Input } from '@/components/ui/input';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Textarea } from '@/components/ui/textarea';
import { StopRunDialog } from '@/features/live-run/StopRunDialog';
import { useRunStream } from '@/features/live-run/useRunStream';
import { HeadersField } from '@/features/run-config/HeadersField';
import { HostConfirmDialog } from '@/features/run-config/HostConfirmDialog';
import {
  BODY_METHODS,
  fromRunConfig,
  HTTP_METHODS,
  isLocalOrPrivateHost,
  runFormSchema,
  toRunConfig,
  toTargetConfig,
} from '@/features/run-config/schema';
import { api } from '@/lib/api-client';
import { cn } from '@/lib/utils';
import { useRunStreamStore } from '@/store/run-stream-store';
import { useSettingsStore } from '@/store/settings-store';
import {
  DEFAULT_RUN_FORM_VALUES,
  getTabDisplayName,
  useWorkbenchStore,
} from '@/store/workbench-store';
import { LoadProfilePreview } from './LoadProfilePreview';
import { PatternSelector } from './PatternSelector';
import { ResultsPanel } from './ResultsPanel';

const METHOD_TEXT_CLASS = {
  GET: 'text-success',
  POST: 'text-warning',
  PUT: 'text-primary',
  PATCH: 'text-primary',
  DELETE: 'text-destructive',
  HEAD: 'text-muted-foreground',
};

const PATTERN_FIELDS = {
  constant: [{ name: 'constant.rps', label: 'Target RPS', placeholder: '100' }],
  ramp: [
    { name: 'ramp.start_rps', label: 'Start RPS', placeholder: '10' },
    { name: 'ramp.end_rps', label: 'End RPS', placeholder: '500' },
  ],
  step: [
    { name: 'step.start_rps', label: 'Start RPS', placeholder: '50' },
    { name: 'step.step_rps', label: 'Step increment (RPS)', placeholder: '50' },
    { name: 'step.step_duration_s', label: 'Step duration (s)', placeholder: '10' },
  ],
  spike: [
    { name: 'spike.base_rps', label: 'Baseline RPS', placeholder: '50' },
    { name: 'spike.spike_rps', label: 'Spike RPS', placeholder: '500' },
    { name: 'spike.spike_at_s', label: 'Spike at (s)', placeholder: '20' },
    { name: 'spike.spike_duration_s', label: 'Spike duration (s)', placeholder: '5' },
  ],
  breakpoint: [
    { name: 'breakpoint.start_rps', label: 'Start RPS', placeholder: '50' },
    { name: 'breakpoint.step_rps', label: 'Step increment (RPS)', placeholder: '50' },
    { name: 'breakpoint.step_duration_s', label: 'Step duration (s)', placeholder: '10' },
    { name: 'breakpoint.max_rps', label: 'Max RPS', placeholder: '5000' },
  ],
};

function computeBreakpointDuration(bp) {
  const start = Math.max(1, Number(bp?.start_rps) || 50);
  const step = Math.max(1, Number(bp?.step_rps) || 50);
  const stepDur = Math.max(1, Number(bp?.step_duration_s) || 10);
  const maxRps = Math.max(start, Number(bp?.max_rps) || 5000);
  const steps = Math.floor((maxRps - start) / step) + 1;
  return Math.min(3600, Math.ceil(steps * stepDur));
}

function NumericInputField({
  control,
  name,
  label,
  min = 0,
  max,
  step = 'any',
  placeholder,
  disabled,
}) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className="space-y-1.5">
          <FormLabel className="text-xs font-normal text-muted-foreground">{label}</FormLabel>
          <FormControl>
            <Input
              type="number"
              min={min}
              max={max}
              step={step}
              placeholder={placeholder}
              disabled={disabled}
              className="h-9 tabular-nums"
              {...field}
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  );
}

function TargetSwitchField({ control, name, label, disabled }) {
  const id = `workbench-${name.replace(/\./g, '-')}`;
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className="flex items-center justify-between space-y-0 py-1.5">
          <FormLabel htmlFor={id} className="cursor-pointer text-xs font-normal text-foreground">
            {label}
          </FormLabel>
          <FormControl>
            <Switch
              id={id}
              checked={Boolean(field.value)}
              onCheckedChange={field.onChange}
              disabled={disabled}
            />
          </FormControl>
        </FormItem>
      )}
    />
  );
}

function WorkbenchTabBar({ tabs, activeTabId, onSelectTab, onAddTab, onCloseTab }) {
  return (
    <div className="flex items-end gap-1 overflow-x-auto overflow-y-hidden border-b bg-muted/35 px-4 pt-2">
      {tabs.map((tab) => {
        const isCurrent = tab.id === activeTabId;
        const method = tab.config?.target?.method ?? 'GET';
        const title = getTabDisplayName(tab);

        return (
          <div
            key={tab.id}
            role="tab"
            aria-selected={isCurrent}
            tabIndex={0}
            onClick={() => onSelectTab(tab)}
            onKeyDown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                onSelectTab(tab);
              }
            }}
            className={cn(
              'group relative flex h-8 max-w-[220px] shrink-0 cursor-pointer items-center gap-2 rounded-t-md border px-3 text-xs transition-colors',
              isCurrent
                ? 'top-px border-border border-b-background bg-background font-medium text-foreground'
                : 'border-transparent text-muted-foreground hover:bg-muted/60 hover:text-foreground',
            )}
          >
            <span
              className={cn(
                'shrink-0 text-[10px] font-semibold uppercase tracking-wide',
                METHOD_TEXT_CLASS[method] ?? 'text-muted-foreground',
              )}
            >
              {method}
            </span>
            <span className="truncate">{title}</span>
            <button
              type="button"
              aria-label={`Close ${title}`}
              onClick={(event) => {
                event.stopPropagation();
                onCloseTab(tab);
              }}
              className="ml-0.5 rounded p-0.5 text-muted-foreground opacity-60 transition-opacity hover:bg-muted hover:text-foreground group-hover:opacity-100"
            >
              <XIcon className="h-3 w-3" aria-hidden="true" />
            </button>
          </div>
        );
      })}

      <button
        type="button"
        aria-label="New test tab"
        onClick={onAddTab}
        className="mb-1 ml-1 inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
      >
        <PlusIcon className="h-3.5 w-3.5" aria-hidden="true" />
      </button>
    </div>
  );
}

export function TestWorkbench({ routeRunId }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const tabs = useWorkbenchStore((s) => s.tabs);
  const activeTabId = useWorkbenchStore((s) => s.activeTabId);
  const selectTab = useWorkbenchStore((s) => s.selectTab);
  const addTab = useWorkbenchStore((s) => s.addTab);
  const closeTab = useWorkbenchStore((s) => s.closeTab);
  const updateTabConfig = useWorkbenchStore((s) => s.updateTabConfig);
  const saveTab = useWorkbenchStore((s) => s.saveTab);
  const bindTabToRun = useWorkbenchStore((s) => s.bindTabToRun);
  const openRunInTab = useWorkbenchStore((s) => s.openRunInTab);
  const setTabResultsTab = useWorkbenchStore((s) => s.setTabResultsTab);
  const ensureDraftTab = useWorkbenchStore((s) => s.ensureDraftTab);

  const warnExternalHost = useSettingsStore((s) => s.warnExternalHost);
  const defaultDurationS = useSettingsStore((s) => s.defaultDurationS);
  const defaultMaxConcurrency = useSettingsStore((s) => s.defaultMaxConcurrency);

  const { runQuery, stopMutation } = useRunStream(routeRunId);
  const streamStatus = useRunStreamStore((s) => s.status);

  const [configTab, setConfigTab] = useState('pattern');
  const [confirmValues, setConfirmValues] = useState(null);
  const [topPaneHeight, setTopPaneHeight] = useState(null);
  const [probeState, setProbeState] = useState(null);

  const activeTab = tabs.find((t) => t.id === activeTabId) ?? tabs[0];
  const activeTabRef = useRef(activeTab);
  activeTabRef.current = activeTab;

  const hydratedRunRef = useRef(null);
  const lastFormTabIdRef = useRef(activeTab.id);
  const topPaneRef = useRef(null);

  const effectiveRunId = routeRunId ?? activeTab.runId ?? undefined;
  const isActive = Boolean(
    routeRunId &&
    (streamStatus === 'pending' || streamStatus === 'running' || streamStatus === 'stopping'),
  );

  const form = useForm({
    resolver: zodResolver(runFormSchema),
    defaultValues: activeTab.config,
  });

  // Ensure route <-> active tab stays synchronized.
  useEffect(() => {
    if (!routeRunId) {
      hydratedRunRef.current = null;
      ensureDraftTab();
      return;
    }

    const runConfig = runQuery.data?.config;
    if (!runConfig) {
      openRunInTab(routeRunId);
      return;
    }

    if (hydratedRunRef.current !== routeRunId) {
      hydratedRunRef.current = routeRunId;
      const fallback = {
        ...DEFAULT_RUN_FORM_VALUES,
        duration_s: defaultDurationS ?? DEFAULT_RUN_FORM_VALUES.duration_s,
        max_concurrency: defaultMaxConcurrency ?? DEFAULT_RUN_FORM_VALUES.max_concurrency,
      };
      const mapped = fromRunConfig(runConfig, fallback);
      const tab = openRunInTab(routeRunId, mapped);
      form.reset(mapped);
      lastFormTabIdRef.current = tab.id;
    }
  }, [
    routeRunId,
    runQuery.data,
    defaultDurationS,
    defaultMaxConcurrency,
    ensureDraftTab,
    openRunInTab,
    form,
  ]);

  // Reset form only when switching workbench tabs.
  useEffect(() => {
    if (lastFormTabIdRef.current !== activeTab.id) {
      lastFormTabIdRef.current = activeTab.id;
      form.reset(activeTab.config);
    }
  }, [activeTab.id, activeTab.config, form]);

  // Keep current tab config persisted in store as the user edits.
  useEffect(() => {
    const subscription = form.watch((values) => {
      updateTabConfig(activeTabRef.current.id, values);
    });
    return () => subscription.unsubscribe();
  }, [form, updateTabConfig]);

  const watchedValues = useWatch({ control: form.control });
  const patternType = watchedValues?.patternType ?? 'constant';
  const method = watchedValues?.target?.method ?? 'GET';
  const headersCount = watchedValues?.target?.headers?.length ?? 0;
  const displayName = getTabDisplayName({
    config: {
      name: watchedValues?.name,
      target: { url: watchedValues?.target?.url },
    },
  });
  const showBody = BODY_METHODS.has(method);
  const isBreakpoint = patternType === 'breakpoint';
  const targetUrl = watchedValues?.target?.url ?? '';
  const hasUrl = Boolean(targetUrl.trim());
  const isLocalTarget = hasUrl ? isLocalOrPrivateHost(targetUrl.trim()) : null;
  const probeKey = `${activeTab.id}|${method}|${targetUrl}`;
  const visibleProbe = probeState?.key === probeKey ? probeState.result : null;

  const probeMutation = useMutation({
    mutationFn: ({ target }) => api.probeTarget(target),
    onSuccess: (result, variables) => {
      setProbeState({ key: variables.key, result });
    },
    onError: (error) => {
      toast.error(error?.message ?? 'Probe failed');
    },
  });

  const handleProbe = async () => {
    const valid = await form.trigger([
      'target.url',
      'target.method',
      'target.headers',
      'target.timeout_ms',
    ]);
    if (!valid) return;
    const values = form.getValues();
    probeMutation.mutate({
      key: `${activeTab.id}|${values.target.method}|${values.target.url}`,
      target: toTargetConfig(values),
    });
  };

  const startMutation = useMutation({
    mutationFn: (values) => api.createRun(toRunConfig(values)),
    onSuccess: ({ id }, values) => {
      bindTabToRun(activeTabRef.current.id, id, values);
      setConfirmValues(null);
      hydratedRunRef.current = id;
      navigate(`/runs/${encodeURIComponent(id)}`);
    },
    onError: (error) => {
      setConfirmValues(null);
      toast.error(error?.message ?? 'Failed to start run');
    },
  });

  const handleValidSubmit = (values) => {
    if (warnExternalHost && !isLocalOrPrivateHost(values.target.url)) {
      setConfirmValues(values);
      return;
    }
    startMutation.mutate(values);
  };

  const handleInvalidSubmit = (errors) => {
    if (errors?.target?.url || errors?.target?.method) {
      setConfigTab('pattern');
      return;
    }
    if (errors?.target?.headers) {
      setConfigTab('headers');
      return;
    }
    if (errors?.target?.body) {
      setConfigTab('body');
      return;
    }
    if (errors?.target?.timeout_ms || errors?.warmup_s || errors?.abort_on_error_rate_pct) {
      setConfigTab('limits');
      return;
    }
    setConfigTab('pattern');
  };

  const renameMutation = useMutation({
    mutationFn: ({ id, name }) => api.renameRun(id, name),
    onSuccess: (updated) => {
      queryClient.setQueryData(['run', updated.id], updated);
      queryClient.invalidateQueries({ queryKey: ['runs'] });
    },
  });

  const handleSave = async () => {
    const values = form.getValues();
    const tabId = activeTabRef.current.id;
    saveTab(tabId, values);

    const runId = routeRunId ?? activeTabRef.current.runId;
    const trimmedName = values.name?.trim();
    if (runId && trimmedName) {
      try {
        await renameMutation.mutateAsync({ id: runId, name: trimmedName });
      } catch (error) {
        toast.error(error?.message ?? 'Failed to save test name');
        return;
      }
    }

    toast.success('Test saved');
  };

  const handleSelectTab = (tab) => {
    selectTab(tab.id);
    if (tab.runId) {
      navigate(`/runs/${encodeURIComponent(tab.runId)}`);
    } else {
      navigate('/');
    }
  };

  const handleAddTab = () => {
    addTab();
    navigate('/');
  };

  const handleCloseTab = (closedTab) => {
    const wasCurrent = closedTab.id === activeTab.id;
    const nextTab = closeTab(closedTab.id);
    if (wasCurrent || (routeRunId && closedTab.runId === routeRunId)) {
      if (nextTab?.runId) {
        navigate(`/runs/${encodeURIComponent(nextTab.runId)}`);
      } else {
        navigate('/');
      }
    }
  };

  const handleDividerPointerDown = (event) => {
    event.preventDefault();
    const startY = event.clientY;
    const startHeight = topPaneRef.current?.getBoundingClientRect().height ?? 320;

    const handleMove = (moveEvent) => {
      const delta = moveEvent.clientY - startY;
      const nextHeight = Math.min(560, Math.max(220, Math.round(startHeight + delta)));
      setTopPaneHeight(nextHeight);
    };

    const handleUp = () => {
      window.removeEventListener('pointermove', handleMove);
      window.removeEventListener('pointerup', handleUp);
    };

    window.addEventListener('pointermove', handleMove);
    window.addEventListener('pointerup', handleUp);
  };

  const patternParamFields = PATTERN_FIELDS[patternType] ?? PATTERN_FIELDS.constant;

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-background">
      <WorkbenchTabBar
        tabs={tabs}
        activeTabId={activeTab.id}
        onSelectTab={handleSelectTab}
        onAddTab={handleAddTab}
        onCloseTab={handleCloseTab}
      />

      <Form {...form}>
        <form
          onSubmit={form.handleSubmit(handleValidSubmit, handleInvalidSubmit)}
          noValidate
          className="flex min-h-0 flex-1 flex-col"
        >
          <div
            ref={topPaneRef}
            style={topPaneHeight ? { height: `${topPaneHeight}px` } : undefined}
            className={cn('shrink-0', topPaneHeight && 'overflow-y-auto')}
          >
            <div className="space-y-3 px-6 pt-3 pb-0">
              <div className="flex flex-wrap items-center justify-between gap-3 text-xs">
                <div className="flex items-center gap-1.5">
                  <span className="text-muted-foreground">Tests /</span>
                  <FormField
                    control={form.control}
                    name="name"
                    render={({ field }) => (
                      <input
                        type="text"
                        aria-label="Test name"
                        placeholder={
                          displayName === 'Untitled test' ? 'Untitled test' : displayName
                        }
                        disabled={isActive}
                        onKeyDown={(event) => {
                          if (event.key === 'Enter') {
                            event.preventDefault();
                            void handleSave();
                            event.currentTarget.blur();
                          }
                        }}
                        className="min-w-[140px] rounded px-1.5 py-0.5 text-xs font-medium text-foreground placeholder:text-muted-foreground hover:bg-muted/50 focus:bg-background focus:outline-none focus:ring-1 focus:ring-ring disabled:cursor-not-allowed disabled:opacity-70"
                        {...field}
                      />
                    )}
                  />
                </div>

                <div className="flex items-center gap-4 tabular-nums">
                  {visibleProbe && (
                    <span className={visibleProbe.ok ? 'text-success' : 'text-destructive'}>
                      {visibleProbe.status
                        ? `${visibleProbe.status}${visibleProbe.protocol ? ` · ${visibleProbe.protocol}` : ''} · ${visibleProbe.latency_ms} ms`
                        : `${visibleProbe.err_kind ?? 'error'} · ${visibleProbe.latency_ms} ms`}
                    </span>
                  )}
                  {hasUrl && (
                    <span className="text-muted-foreground">
                      {isLocalTarget ? 'Local' : 'Deployed'}
                    </span>
                  )}
                </div>
              </div>

              <div className="flex flex-wrap items-start gap-2">
                <FormField
                  control={form.control}
                  name="target.method"
                  render={({ field }) => (
                    <FormItem className="w-[100px] shrink-0">
                      <Select
                        value={field.value}
                        onValueChange={field.onChange}
                        disabled={isActive}
                      >
                        <FormControl>
                          <SelectTrigger
                            aria-label="HTTP method"
                            className={cn(
                              'h-9 font-semibold',
                              METHOD_TEXT_CLASS[field.value] ?? 'text-foreground',
                            )}
                          >
                            <SelectValue />
                          </SelectTrigger>
                        </FormControl>
                        <SelectContent>
                          {HTTP_METHODS.map((m) => (
                            <SelectItem
                              key={m}
                              value={m}
                              className={cn('font-semibold', METHOD_TEXT_CLASS[m])}
                            >
                              {m}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name="target.url"
                  render={({ field }) => (
                    <FormItem className="min-w-[240px] flex-1 space-y-1">
                      <FormControl>
                        <Input
                          type="url"
                          aria-label="Target URL"
                          placeholder="http://localhost:8080/api/items"
                          disabled={isActive}
                          className="h-9"
                          {...field}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <div className="flex shrink-0 items-center gap-2">
                  {isActive ? (
                    <StopRunDialog
                      status={streamStatus}
                      isPending={stopMutation.isPending}
                      onConfirm={() => stopMutation.mutate()}
                      className="h-9 px-4"
                    />
                  ) : (
                    <Button type="submit" disabled={startMutation.isPending} className="h-9 px-4">
                      {startMutation.isPending && (
                        <Loader2Icon className="animate-spin" aria-hidden="true" />
                      )}
                      {startMutation.isPending ? 'Starting' : 'Start test'}
                    </Button>
                  )}

                  <Button
                    type="button"
                    variant="outline"
                    onClick={handleProbe}
                    disabled={isActive || probeMutation.isPending}
                    className="h-9 px-3.5"
                  >
                    {probeMutation.isPending && (
                      <Loader2Icon className="animate-spin" aria-hidden="true" />
                    )}
                    Probe
                  </Button>

                  <Button
                    type="button"
                    variant="outline"
                    onClick={handleSave}
                    disabled={isActive || renameMutation.isPending}
                    className="h-9 px-4"
                  >
                    Save
                  </Button>
                </div>
              </div>

              <div
                role="tablist"
                aria-label="Test configuration"
                className="flex items-center gap-6 border-b"
              >
                {[
                  { id: 'pattern', label: 'Pattern' },
                  {
                    id: 'headers',
                    label: headersCount > 0 ? `Headers (${headersCount})` : 'Headers',
                  },
                  { id: 'body', label: 'Body' },
                  { id: 'limits', label: 'Limits' },
                ].map((subTab) => {
                  const selected = configTab === subTab.id;
                  return (
                    <button
                      key={subTab.id}
                      type="button"
                      role="tab"
                      aria-selected={selected}
                      onClick={() => setConfigTab(subTab.id)}
                      className={cn(
                        '-mb-px border-b-2 py-2 text-sm transition-colors',
                        selected
                          ? 'border-primary font-medium text-foreground'
                          : 'border-transparent text-muted-foreground hover:text-foreground',
                      )}
                    >
                      {subTab.label}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="px-6 py-4">
              {configTab === 'pattern' && (
                <div className="flex flex-col gap-5 lg:flex-row lg:items-start">
                  <div className="min-w-0 flex-1 space-y-4">
                    <PatternSelector
                      value={patternType}
                      disabled={isActive}
                      onChange={(nextType) => {
                        form.setValue('patternType', nextType, { shouldDirty: true });
                        if (nextType === 'breakpoint') {
                          const needed = computeBreakpointDuration(form.getValues('breakpoint'));
                          const currentDur = Number(form.getValues('duration_s')) || 0;
                          if (currentDur < needed) {
                            form.setValue('duration_s', needed, { shouldDirty: true });
                          }
                        }
                      }}
                    />

                    {isBreakpoint && (
                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <div className="flex items-center gap-2">
                          <span className="text-xs text-muted-foreground">Stop on</span>
                          <div className="inline-flex items-center rounded-md bg-muted p-0.5">
                            {[
                              { id: 'sla', label: 'Healthy SLA' },
                              { id: 'crash', label: 'Until crash' },
                            ].map((mode) => {
                              const isCrashMode = Number(watchedValues?.thresholds?.p95_ms) === 0;
                              const selected =
                                (mode.id === 'crash' && isCrashMode) ||
                                (mode.id === 'sla' && !isCrashMode);
                              return (
                                <button
                                  key={mode.id}
                                  type="button"
                                  disabled={isActive}
                                  onClick={() => {
                                    if (mode.id === 'crash') {
                                      form.setValue('thresholds.p95_ms', 0, { shouldDirty: true });
                                      form.setValue('thresholds.error_rate_pct', 25, {
                                        shouldDirty: true,
                                      });
                                    } else {
                                      form.setValue('thresholds.p95_ms', 500, {
                                        shouldDirty: true,
                                      });
                                      form.setValue('thresholds.error_rate_pct', 1, {
                                        shouldDirty: true,
                                      });
                                    }
                                  }}
                                  className={cn(
                                    'rounded-[5px] border px-2.5 py-1 text-xs font-medium transition-colors disabled:opacity-60',
                                    selected
                                      ? 'border-border bg-background text-foreground'
                                      : 'border-transparent text-muted-foreground hover:text-foreground',
                                  )}
                                >
                                  {mode.label}
                                </button>
                              );
                            })}
                          </div>
                        </div>

                        {(() => {
                          const needed = computeBreakpointDuration(watchedValues?.breakpoint);
                          const currentDur = Number(watchedValues?.duration_s) || 0;
                          if (currentDur >= needed) return null;
                          return (
                            <button
                              type="button"
                              disabled={isActive}
                              onClick={() =>
                                form.setValue('duration_s', needed, { shouldDirty: true })
                              }
                              className="text-xs text-primary hover:underline disabled:opacity-60"
                            >
                              Fit {needed}s to reach Max RPS
                            </button>
                          );
                        })()}
                      </div>
                    )}

                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                      {patternParamFields.map((param) => (
                        <NumericInputField
                          key={param.name}
                          control={form.control}
                          name={param.name}
                          label={param.label}
                          placeholder={param.placeholder}
                          disabled={isActive}
                        />
                      ))}

                      <NumericInputField
                        control={form.control}
                        name="duration_s"
                        label={isBreakpoint ? 'Max duration (s)' : 'Duration (s)'}
                        min={1}
                        placeholder="60"
                        disabled={isActive}
                      />

                      <NumericInputField
                        control={form.control}
                        name="thresholds.p95_ms"
                        label="Max p95 latency (ms)"
                        placeholder="500"
                        disabled={isActive}
                      />

                      <NumericInputField
                        control={form.control}
                        name="thresholds.error_rate_pct"
                        label="Max error rate (%)"
                        max={100}
                        placeholder="1.0"
                        disabled={isActive}
                      />

                      <NumericInputField
                        control={form.control}
                        name="max_concurrency"
                        label="Max concurrency"
                        min={1}
                        max={100000}
                        step={1}
                        placeholder="500"
                        disabled={isActive}
                      />
                    </div>
                  </div>

                  <div className="w-full shrink-0 border-t pt-4 lg:w-[270px] lg:border-t-0 lg:border-l lg:pt-0 lg:pl-5 xl:w-[300px]">
                    <LoadProfilePreview values={watchedValues} />
                  </div>
                </div>
              )}

              {configTab === 'headers' && (
                <div className="max-w-2xl">
                  <HeadersField disabled={isActive} />
                </div>
              )}

              {configTab === 'body' && (
                <div className="max-w-2xl">
                  {showBody ? (
                    <FormField
                      control={form.control}
                      name="target.body"
                      render={({ field }) => (
                        <FormItem className="space-y-1.5">
                          <FormLabel className="text-xs font-normal text-muted-foreground">
                            Request body
                          </FormLabel>
                          <FormControl>
                            <Textarea
                              rows={5}
                              placeholder='{"key": "value"}'
                              disabled={isActive}
                              className="font-mono text-xs"
                              {...field}
                            />
                          </FormControl>
                          <FormMessage />
                        </FormItem>
                      )}
                    />
                  ) : (
                    <p className="py-4 text-xs text-muted-foreground">
                      {method} requests do not include a request body.
                    </p>
                  )}
                </div>
              )}

              {configTab === 'limits' && (
                <div className="max-w-2xl space-y-5">
                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                    <NumericInputField
                      control={form.control}
                      name="duration_s"
                      label={isBreakpoint ? 'Max duration (s)' : 'Duration (s)'}
                      min={1}
                      placeholder="60"
                      disabled={isActive}
                    />
                    <NumericInputField
                      control={form.control}
                      name="max_concurrency"
                      label="Max concurrency"
                      min={1}
                      max={100000}
                      step={1}
                      placeholder="500"
                      disabled={isActive}
                    />
                    <NumericInputField
                      control={form.control}
                      name="target.timeout_ms"
                      label="Timeout (ms)"
                      min={100}
                      step={1}
                      placeholder="5000"
                      disabled={isActive}
                    />
                    <NumericInputField
                      control={form.control}
                      name="thresholds.p95_ms"
                      label="Max p95 latency (ms)"
                      placeholder="500"
                      disabled={isActive}
                    />
                    <NumericInputField
                      control={form.control}
                      name="thresholds.error_rate_pct"
                      label="Max error rate (%)"
                      max={100}
                      placeholder="1.0"
                      disabled={isActive}
                    />
                    <NumericInputField
                      control={form.control}
                      name="warmup_s"
                      label="Warm-up (s)"
                      min={0}
                      placeholder="0"
                      disabled={isActive}
                    />
                    <NumericInputField
                      control={form.control}
                      name="abort_on_error_rate_pct"
                      label="Safety abort error (%)"
                      min={0}
                      max={100}
                      placeholder="0"
                      disabled={isActive}
                    />
                  </div>

                  <div className="grid grid-cols-1 gap-x-8 gap-y-1 border-t pt-4 sm:grid-cols-2">
                    <TargetSwitchField
                      control={form.control}
                      name="target.http2"
                      label="HTTP/2"
                      disabled={isActive}
                    />
                    <TargetSwitchField
                      control={form.control}
                      name="target.follow_redirects"
                      label="Follow redirects"
                      disabled={isActive}
                    />
                    <TargetSwitchField
                      control={form.control}
                      name="target.insecure_tls"
                      label="Allow self-signed TLS"
                      disabled={isActive}
                    />
                    <TargetSwitchField
                      control={form.control}
                      name="target.disable_keepalives"
                      label="Disable keep-alive"
                      disabled={isActive}
                    />
                  </div>
                </div>
              )}
            </div>
          </div>

          <div
            role="separator"
            aria-orientation="horizontal"
            aria-label="Resize configuration and results panes"
            onPointerDown={handleDividerPointerDown}
            onDoubleClick={() => setTopPaneHeight(null)}
            className="flex h-3 shrink-0 cursor-row-resize items-center justify-center border-y bg-muted/20 hover:bg-muted/40"
          >
            <span className="h-1 w-9 rounded-full bg-border" aria-hidden="true" />
          </div>

          <ResultsPanel
            runId={effectiveRunId}
            runQuery={runQuery}
            activeTab={activeTab.resultsTab ?? 'summary'}
            onTabChange={(nextResultsTab) => setTabResultsTab(activeTab.id, nextResultsTab)}
          />
        </form>
      </Form>

      <HostConfirmDialog
        open={confirmValues !== null}
        onOpenChange={(open) => {
          if (!open) setConfirmValues(null);
        }}
        onConfirm={() => {
          if (confirmValues) startMutation.mutate(confirmValues);
        }}
        isPending={startMutation.isPending}
      />
    </div>
  );
}
