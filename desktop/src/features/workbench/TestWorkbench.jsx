import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation } from '@tanstack/react-query';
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
} from '@/features/run-config/schema';
import { api } from '@/lib/api-client';
import { cn } from '@/lib/utils';
import { DEFAULT_RUN_FORM_VALUES, useConfigStore } from '@/store/config-store';
import { useRunStreamStore } from '@/store/run-stream-store';
import { useSettingsStore } from '@/store/settings-store';
import { getTabDisplayName, useWorkbenchStore } from '@/store/workbench-store';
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

function WorkbenchTabBar({ tabs, activeTabId, onSelectTab, onAddTab, onCloseTab }) {
  return (
    <div className="flex items-end gap-1 overflow-x-auto border-b bg-muted/35 px-4 pt-2">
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
              'group flex h-8 max-w-[220px] shrink-0 cursor-pointer items-center gap-2 rounded-t-md border px-3 text-xs transition-colors',
              isCurrent
                ? '-mb-px border-border border-b-background bg-background font-medium text-foreground'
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

  const setLastConfig = useConfigStore((s) => s.setLastConfig);
  const warnExternalHost = useSettingsStore((s) => s.warnExternalHost);
  const defaultDurationS = useSettingsStore((s) => s.defaultDurationS);
  const defaultMaxConcurrency = useSettingsStore((s) => s.defaultMaxConcurrency);

  const { runQuery, stopMutation } = useRunStream(routeRunId);
  const streamStatus = useRunStreamStore((s) => s.status);

  const [configTab, setConfigTab] = useState('pattern');
  const [confirmValues, setConfirmValues] = useState(null);
  const [topPaneHeight, setTopPaneHeight] = useState(null);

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

  const startMutation = useMutation({
    mutationFn: (values) => api.createRun(toRunConfig(values)),
    onSuccess: ({ id }, values) => {
      setLastConfig(values);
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
    if (errors?.target?.timeout_ms) {
      setConfigTab('limits');
      return;
    }
    setConfigTab('pattern');
  };

  const handleSave = () => {
    const values = form.getValues();
    saveTab(activeTab.id, values);
    setLastConfig(values);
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
              <div className="flex items-center gap-1.5 text-xs">
                <span className="text-muted-foreground">Tests /</span>
                <FormField
                  control={form.control}
                  name="name"
                  render={({ field }) => (
                    <input
                      type="text"
                      aria-label="Test name"
                      placeholder={displayName === 'Untitled test' ? 'Untitled test' : displayName}
                      disabled={isActive}
                      className="min-w-[140px] rounded px-1.5 py-0.5 text-xs font-medium text-foreground placeholder:text-muted-foreground hover:bg-muted/50 focus:bg-background focus:outline-none focus:ring-1 focus:ring-ring disabled:cursor-not-allowed disabled:opacity-70"
                      {...field}
                    />
                  )}
                />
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
                    onClick={handleSave}
                    disabled={isActive}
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
                      onChange={(nextType) =>
                        form.setValue('patternType', nextType, { shouldDirty: true })
                      }
                    />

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
                <div className="grid max-w-2xl grid-cols-1 gap-3 sm:grid-cols-3">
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
