import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation } from '@tanstack/react-query';
import { Loader2Icon } from 'lucide-react';
import { useState } from 'react';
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
import { Label } from '@/components/ui/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Separator } from '@/components/ui/separator';
import { Textarea } from '@/components/ui/textarea';
import { api } from '@/lib/api-client';
import { cn } from '@/lib/utils';
import { useConfigStore } from '@/store/config-store';
import { useSettingsStore } from '@/store/settings-store';
import { HeadersField } from './HeadersField';
import { HostConfirmDialog } from './HostConfirmDialog';
import { PatternTabs } from './PatternTabs';
import {
  BODY_METHODS,
  HTTP_METHODS,
  isLocalOrPrivateHost,
  runFormSchema,
  toRunConfig,
} from './schema';

export function RunConfigForm() {
  const navigate = useNavigate();
  const lastConfig = useConfigStore((s) => s.lastConfig);
  const setLastConfig = useConfigStore((s) => s.setLastConfig);
  const warnExternalHost = useSettingsStore((s) => s.warnExternalHost);
  const [confirmValues, setConfirmValues] = useState(null);

  const form = useForm({
    resolver: zodResolver(runFormSchema),
    defaultValues: lastConfig,
  });

  const method = useWatch({ control: form.control, name: 'target.method' });
  const patternType = useWatch({ control: form.control, name: 'patternType' });
  const showBody = BODY_METHODS.has(method);
  const isBreakpoint = patternType === 'breakpoint';

  const startMutation = useMutation({
    mutationFn: (values) => api.createRun(toRunConfig(values)),
    onSuccess: ({ id }, values) => {
      setLastConfig(values);
      setConfirmValues(null);
      navigate(`/runs/${encodeURIComponent(id)}`);
    },
    onError: (error) => {
      setConfirmValues(null);
      toast.error(error?.message ?? 'Failed to start run');
    },
  });

  const handleSubmit = (values) => {
    if (warnExternalHost && !isLocalOrPrivateHost(values.target.url)) {
      setConfirmValues(values);
      return;
    }
    startMutation.mutate(values);
  };

  return (
    <div className="mx-auto w-full max-w-[640px] px-6 py-8">
      <Form {...form}>
        <form onSubmit={form.handleSubmit(handleSubmit)} className="space-y-6" noValidate>
          <section className="space-y-4">
            <FormField
              control={form.control}
              name="name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>Name</FormLabel>
                  <FormControl>
                    <Input placeholder="Optional test name" {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />

            <div className="grid grid-cols-[120px_1fr] gap-3">
              <FormField
                control={form.control}
                name="target.method"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>Method</FormLabel>
                    <Select value={field.value} onValueChange={field.onChange}>
                      <FormControl>
                        <SelectTrigger>
                          <SelectValue />
                        </SelectTrigger>
                      </FormControl>
                      <SelectContent>
                        {HTTP_METHODS.map((m) => (
                          <SelectItem key={m} value={m}>
                            {m}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name="target.url"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>Target URL</FormLabel>
                    <FormControl>
                      <Input
                        type="url"
                        placeholder="http://localhost:8080/api/items"
                        autoFocus
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>

            <HeadersField />

            <div
              className={cn(
                'grid transition-[grid-template-rows,opacity] duration-200 ease-out',
                showBody
                  ? 'grid-rows-[1fr] opacity-100'
                  : 'pointer-events-none grid-rows-[0fr] opacity-0',
              )}
              aria-hidden={!showBody}
            >
              <div className="overflow-hidden">
                <FormField
                  control={form.control}
                  name="target.body"
                  render={({ field }) => (
                    <FormItem className="pt-1">
                      <FormLabel>Body</FormLabel>
                      <FormControl>
                        <Textarea
                          rows={4}
                          placeholder='{"key": "value"}'
                          className="font-mono text-xs"
                          tabIndex={showBody ? undefined : -1}
                          {...field}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </div>
            </div>
          </section>

          <Separator />

          <section>
            <PatternTabs />
          </section>

          <Separator />

          <section className="space-y-4">
            <div className="grid grid-cols-3 gap-4">
              <FormField
                control={form.control}
                name="duration_s"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{isBreakpoint ? 'Max duration (s)' : 'Duration (s)'}</FormLabel>
                    <FormControl>
                      <Input type="number" min={1} step="any" className="tabular-nums" {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name="max_concurrency"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>Max concurrency</FormLabel>
                    <FormControl>
                      <Input
                        type="number"
                        min={1}
                        max={100000}
                        className="tabular-nums"
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name="target.timeout_ms"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>Timeout (ms)</FormLabel>
                    <FormControl>
                      <Input type="number" min={100} className="tabular-nums" {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>

            <div
              className={cn(
                'space-y-3 transition-colors duration-200',
                isBreakpoint && 'rounded-md border bg-muted/40 p-4',
              )}
            >
              <Label className={cn(isBreakpoint && 'text-foreground')}>Stop thresholds</Label>
              <div className="grid grid-cols-2 gap-4">
                <FormField
                  control={form.control}
                  name="thresholds.p95_ms"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>Max p95 latency (ms)</FormLabel>
                      <FormControl>
                        <Input
                          type="number"
                          min={0}
                          step="any"
                          className="tabular-nums"
                          {...field}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name="thresholds.error_rate_pct"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>Max error rate (%)</FormLabel>
                      <FormControl>
                        <Input
                          type="number"
                          min={0}
                          max={100}
                          step="any"
                          className="tabular-nums"
                          {...field}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </div>
            </div>
          </section>

          <div className="flex justify-end pt-2">
            <Button type="submit" disabled={startMutation.isPending}>
              {startMutation.isPending && (
                <Loader2Icon className="animate-spin" aria-hidden="true" />
              )}
              {startMutation.isPending ? 'Starting' : 'Start Test'}
            </Button>
          </div>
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
