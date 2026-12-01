import { useQuery } from '@tanstack/react-query';
import { Loader2Icon } from 'lucide-react';
import { useEffect, useState } from 'react';
import { useTheme } from '@/components/theme-provider';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import { api } from '@/lib/api-client';
import { getEngineInfo, isTauri } from '@/lib/engine';
import { cn } from '@/lib/utils';
import { useConfigStore } from '@/store/config-store';
import { useSettingsStore } from '@/store/settings-store';

const APP_VERSION = '0.1.0';

const SECTIONS = [
  { id: 'general', label: 'General' },
  { id: 'engine', label: 'Engine' },
  { id: 'shortcuts', label: 'Shortcuts' },
  { id: 'about', label: 'About' },
];

const THEME_OPTIONS = [
  { value: 'light', label: 'Light' },
  { value: 'dark', label: 'Dark' },
  { value: 'system', label: 'System' },
];

const SHORTCUT_GROUPS = [
  {
    title: 'NAVIGATION',
    items: [
      { label: 'Command palette', keys: ['Ctrl / Cmd', 'K'] },
      { label: 'Toggle sidebar', keys: ['Ctrl / Cmd', 'B'] },
    ],
  },
  {
    title: 'CONTROLS',
    items: [
      { label: 'Resize sidebar', keys: ['←', '→'] },
      { label: 'Close dialog or palette', keys: ['Esc'] },
    ],
  },
];

function getEngineMode() {
  if (import.meta.env.VITE_USE_MOCK === 'true') {
    return 'Mock';
  }
  return isTauri() ? 'Desktop' : 'Local dev';
}

function clampPositiveInt(raw, min, max) {
  if (!/^\d+$/.test(raw.trim())) {
    return null;
  }
  const value = Number.parseInt(raw, 10);
  if (!Number.isFinite(value) || value < min || value > max) {
    return null;
  }
  return value;
}

function SettingsSection({ title, children }) {
  return (
    <section>
      <h3 className="border-b pb-2 text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
        {title}
      </h3>
      <div>{children}</div>
    </section>
  );
}

function SettingRow({ label, htmlFor, children }) {
  return (
    <div className="flex items-center justify-between gap-4 border-b py-3.5 last:border-b-0">
      {htmlFor ? (
        <Label htmlFor={htmlFor} className="cursor-pointer text-sm font-normal">
          {label}
        </Label>
      ) : (
        <span className="text-sm font-normal">{label}</span>
      )}
      {children}
    </div>
  );
}

function ThemeSegmentedControl({ value, onChange }) {
  return (
    <div
      role="group"
      aria-label="Theme"
      className="inline-flex items-center rounded-md bg-muted p-0.5"
    >
      {THEME_OPTIONS.map((option) => {
        const active = value === option.value;
        return (
          <button
            key={option.value}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(option.value)}
            className={cn(
              'rounded-[5px] border px-3 py-1 text-xs font-medium transition-colors',
              active
                ? 'border-border bg-background text-foreground'
                : 'border-transparent text-muted-foreground hover:text-foreground',
            )}
          >
            {option.label}
          </button>
        );
      })}
    </div>
  );
}

function Keycap({ children }) {
  return (
    <kbd className="inline-flex h-6 min-w-6 items-center justify-center rounded border bg-muted px-1.5 font-mono text-xs text-foreground">
      {children}
    </kbd>
  );
}

function NumericSettingInput({ id, value, min, max, onCommit }) {
  const [draft, setDraft] = useState(String(value));

  useEffect(() => {
    setDraft(String(value));
  }, [value]);

  const handleChange = (event) => {
    const next = event.target.value;
    setDraft(next);
    const parsed = clampPositiveInt(next, min, max);
    if (parsed !== null) {
      onCommit(parsed);
    }
  };

  const handleBlur = () => {
    const parsed = clampPositiveInt(draft, min, max);
    if (parsed !== null) {
      setDraft(String(parsed));
      return;
    }
    setDraft(String(value));
  };

  return (
    <Input
      id={id}
      type="number"
      min={min}
      max={max}
      value={draft}
      onChange={handleChange}
      onBlur={handleBlur}
      className="h-9 w-24 tabular-nums"
    />
  );
}

function GeneralSection() {
  const { theme, setTheme } = useTheme();
  const reduceMotion = useSettingsStore((s) => s.reduceMotion);
  const setReduceMotion = useSettingsStore((s) => s.setReduceMotion);
  const confirmStop = useSettingsStore((s) => s.confirmStop);
  const setConfirmStop = useSettingsStore((s) => s.setConfirmStop);
  const warnExternalHost = useSettingsStore((s) => s.warnExternalHost);
  const setWarnExternalHost = useSettingsStore((s) => s.setWarnExternalHost);
  const defaultDurationS = useSettingsStore((s) => s.defaultDurationS);
  const setDefaultDurationS = useSettingsStore((s) => s.setDefaultDurationS);
  const defaultMaxConcurrency = useSettingsStore((s) => s.defaultMaxConcurrency);
  const setDefaultMaxConcurrency = useSettingsStore((s) => s.setDefaultMaxConcurrency);
  const applyTestDefaults = useConfigStore((s) => s.applyTestDefaults);

  return (
    <div className="space-y-8">
      <SettingsSection title="APPEARANCE">
        <SettingRow label="Theme">
          <ThemeSegmentedControl value={theme} onChange={setTheme} />
        </SettingRow>
        <SettingRow label="Reduce motion" htmlFor="setting-reduce-motion">
          <Switch
            id="setting-reduce-motion"
            checked={reduceMotion}
            onCheckedChange={setReduceMotion}
          />
        </SettingRow>
      </SettingsSection>

      <SettingsSection title="TESTS">
        <SettingRow label="Confirm before stopping a test" htmlFor="setting-confirm-stop">
          <Switch
            id="setting-confirm-stop"
            checked={confirmStop}
            onCheckedChange={setConfirmStop}
          />
        </SettingRow>
        <SettingRow label="Warn on non-local hosts" htmlFor="setting-warn-external-host">
          <Switch
            id="setting-warn-external-host"
            checked={warnExternalHost}
            onCheckedChange={setWarnExternalHost}
          />
        </SettingRow>
        <SettingRow label="Default duration (s)" htmlFor="setting-default-duration">
          <NumericSettingInput
            id="setting-default-duration"
            value={defaultDurationS}
            min={1}
            max={86400}
            onCommit={(next) => {
              setDefaultDurationS(next);
              applyTestDefaults({ duration_s: next });
            }}
          />
        </SettingRow>
        <SettingRow label="Default max concurrency" htmlFor="setting-default-concurrency">
          <NumericSettingInput
            id="setting-default-concurrency"
            value={defaultMaxConcurrency}
            min={1}
            max={100000}
            onCommit={(next) => {
              setDefaultMaxConcurrency(next);
              applyTestDefaults({ max_concurrency: next });
            }}
          />
        </SettingRow>
      </SettingsSection>
    </div>
  );
}

function EngineSection() {
  const healthQuery = useQuery({
    queryKey: ['health'],
    queryFn: ({ signal }) => api.getHealth({ signal }),
  });
  const infoQuery = useQuery({
    queryKey: ['engine-info'],
    queryFn: () => getEngineInfo(),
  });

  const isHealthy = healthQuery.isSuccess;
  const isChecking = healthQuery.isFetching;
  const statusLabel = isChecking ? 'Checking' : isHealthy ? 'Connected' : 'Offline';
  const dotClass = isChecking
    ? 'bg-muted-foreground'
    : isHealthy
      ? 'bg-[hsl(var(--success))]'
      : 'bg-destructive';

  return (
    <div className="space-y-8">
      <SettingsSection title="CONNECTION">
        <SettingRow label="Status">
          <div className="flex items-center gap-3">
            <span className="inline-flex items-center gap-2 text-sm tabular-nums">
              <span className={cn('h-2 w-2 rounded-full', dotClass)} aria-hidden="true" />
              {statusLabel}
            </span>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={isChecking}
              onClick={() => healthQuery.refetch()}
            >
              {isChecking && <Loader2Icon className="animate-spin" aria-hidden="true" />}
              Check
            </Button>
          </div>
        </SettingRow>
        <SettingRow label="Mode">
          <span className="text-sm text-muted-foreground">{getEngineMode()}</span>
        </SettingRow>
        <SettingRow label="Base URL">
          <span className="font-mono text-sm tabular-nums text-muted-foreground">
            {infoQuery.data?.baseUrl ?? '—'}
          </span>
        </SettingRow>
        <SettingRow label="Engine version">
          <span className="font-mono text-sm tabular-nums text-muted-foreground">
            {healthQuery.data?.version ?? '—'}
          </span>
        </SettingRow>
      </SettingsSection>
    </div>
  );
}

function ShortcutsSection() {
  return (
    <div className="space-y-8">
      {SHORTCUT_GROUPS.map((group) => (
        <SettingsSection key={group.title} title={group.title}>
          {group.items.map((item) => (
            <SettingRow key={item.label} label={item.label}>
              <div className="flex items-center gap-1.5">
                {item.keys.map((key) => (
                  <Keycap key={key}>{key}</Keycap>
                ))}
              </div>
            </SettingRow>
          ))}
        </SettingsSection>
      ))}
    </div>
  );
}

function AboutSection() {
  return (
    <div className="space-y-8">
      <SettingsSection title="APPLICATION">
        <SettingRow label="Name">
          <span className="text-sm text-muted-foreground">MaxOut</span>
        </SettingRow>
        <SettingRow label="Version">
          <span className="font-mono text-sm tabular-nums text-muted-foreground">
            {APP_VERSION}
          </span>
        </SettingRow>
        <SettingRow label="Storage">
          <span className="text-sm text-muted-foreground">Local</span>
        </SettingRow>
      </SettingsSection>
    </div>
  );
}

const SECTION_COMPONENTS = {
  general: GeneralSection,
  engine: EngineSection,
  shortcuts: ShortcutsSection,
  about: AboutSection,
};

export function SettingsView() {
  const [activeSection, setActiveSection] = useState('general');
  const activeTab = SECTIONS.find((section) => section.id === activeSection) ?? SECTIONS[0];
  const ActivePanel = SECTION_COMPONENTS[activeTab.id];

  return (
    <div className="flex min-h-0 flex-1 flex-col md:flex-row">
      <nav
        aria-label="Settings sections"
        className="w-full shrink-0 border-b px-3 py-4 md:w-52 md:border-b-0 md:border-r md:py-5"
      >
        <div className="flex gap-1 md:flex-col md:gap-0.5">
          {SECTIONS.map((section) => {
            const active = section.id === activeTab.id;
            return (
              <button
                key={section.id}
                type="button"
                aria-current={active ? 'page' : undefined}
                onClick={() => setActiveSection(section.id)}
                className={cn(
                  'rounded-md px-3 py-2 text-left text-sm transition-colors',
                  active
                    ? 'bg-accent font-medium text-accent-foreground'
                    : 'text-muted-foreground hover:bg-accent/50 hover:text-foreground',
                )}
              >
                {section.label}
              </button>
            );
          })}
        </div>
      </nav>

      <div className="min-w-0 flex-1 px-6 py-6 md:px-10 md:py-7">
        <div className="max-w-2xl">
          <h2 className="mb-6 text-xl font-semibold tracking-tight">{activeTab.label}</h2>
          <ActivePanel />
        </div>
      </div>
    </div>
  );
}
