import { useQuery } from '@tanstack/react-query';
import { useTheme } from '@/components/theme-provider';
import { Label } from '@/components/ui/label';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Separator } from '@/components/ui/separator';
import { api } from '@/lib/api-client';
import { getEngineInfo } from '@/lib/engine';
import { cn } from '@/lib/utils';

const APP_VERSION = '0.1.0';

export function SettingsView() {
  const { theme, setTheme } = useTheme();

  const engineInfoQuery = useQuery({
    queryKey: ['engine-info'],
    queryFn: () => getEngineInfo(),
    retry: false,
  });

  const healthQuery = useQuery({
    queryKey: ['health'],
    queryFn: ({ signal }) => api.getHealth({ signal }),
    retry: false,
  });

  const statusDot = healthQuery.isSuccess
    ? 'bg-success'
    : healthQuery.isError
      ? 'bg-destructive'
      : 'bg-muted-foreground';
  const statusLabel = healthQuery.isSuccess
    ? 'Connected'
    : healthQuery.isError
      ? 'Unreachable'
      : 'Checking';

  return (
    <div className="mx-auto w-full max-w-[640px] space-y-6 px-6 py-8">
      <section className="flex items-center justify-between gap-4">
        <Label htmlFor="settings-theme">Theme</Label>
        <Select value={theme} onValueChange={setTheme}>
          <SelectTrigger id="settings-theme" className="w-40">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="system">System</SelectItem>
            <SelectItem value="light">Light</SelectItem>
            <SelectItem value="dark">Dark</SelectItem>
          </SelectContent>
        </Select>
      </section>

      <Separator />

      <section className="space-y-4">
        <div className="flex items-center justify-between gap-4 text-sm">
          <span className="text-muted-foreground">Engine status</span>
          <span className="inline-flex items-center gap-1.5 font-medium">
            <span className={cn('h-2 w-2 rounded-full', statusDot)} aria-hidden="true" />
            {statusLabel}
          </span>
        </div>

        <div className="flex items-center justify-between gap-4 text-sm">
          <span className="text-muted-foreground">Engine URL</span>
          <span className="font-mono text-xs tabular-nums">
            {engineInfoQuery.data?.baseUrl ?? '—'}
          </span>
        </div>

        <div className="flex items-center justify-between gap-4 text-sm">
          <span className="text-muted-foreground">Engine version</span>
          <span className="tabular-nums">{healthQuery.data?.version ?? '—'}</span>
        </div>

        <div className="flex items-center justify-between gap-4 text-sm">
          <span className="text-muted-foreground">App version</span>
          <span className="tabular-nums">{APP_VERSION}</span>
        </div>
      </section>
    </div>
  );
}

