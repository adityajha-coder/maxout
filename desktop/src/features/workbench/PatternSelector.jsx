import { cn } from '@/lib/utils';

const PATTERNS = [
  { id: 'constant', label: 'Constant' },
  { id: 'ramp', label: 'Ramp' },
  { id: 'step', label: 'Step' },
  { id: 'spike', label: 'Spike' },
  { id: 'breakpoint', label: 'Breakpoint' },
];

export function PatternSelector({ value, onChange, disabled }) {
  return (
    <div
      role="radiogroup"
      aria-label="Load pattern"
      className="grid grid-cols-2 gap-2.5 sm:grid-cols-5"
    >
      {PATTERNS.map((pattern) => {
        const isSelected = value === pattern.id;
        return (
          <button
            key={pattern.id}
            type="button"
            role="radio"
            aria-checked={isSelected}
            disabled={disabled}
            onClick={() => onChange(pattern.id)}
            className={cn(
              'flex items-center justify-center rounded-lg border px-3 py-2 text-xs transition-colors disabled:cursor-not-allowed disabled:opacity-60',
              isSelected
                ? 'border-primary bg-primary/[0.04] font-medium text-foreground'
                : 'border-border bg-background text-muted-foreground hover:bg-muted/40 hover:text-foreground',
            )}
          >
            {pattern.label}
          </button>
        );
      })}
    </div>
  );
}
