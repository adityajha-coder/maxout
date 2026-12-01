import { cn } from '@/lib/utils';

const PATTERNS = [
  {
    id: 'constant',
    label: 'Constant',
    icon: (
      <svg viewBox="0 0 48 24" className="h-6 w-12" fill="none" aria-hidden="true">
        <line
          x1="4"
          y1="13"
          x2="44"
          y2="13"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
        />
      </svg>
    ),
  },
  {
    id: 'ramp',
    label: 'Ramp',
    icon: (
      <svg viewBox="0 0 48 24" className="h-6 w-12" fill="none" aria-hidden="true">
        <line
          x1="4"
          y1="19"
          x2="44"
          y2="6"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
        />
      </svg>
    ),
  },
  {
    id: 'step',
    label: 'Step',
    icon: (
      <svg viewBox="0 0 48 24" className="h-6 w-12" fill="none" aria-hidden="true">
        <polyline
          points="4,19 14,19 14,15 24,15 24,10 34,10 34,6 44,6"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
    ),
  },
  {
    id: 'spike',
    label: 'Spike',
    icon: (
      <svg viewBox="0 0 48 24" className="h-6 w-12" fill="none" aria-hidden="true">
        <polyline
          points="4,18 18,18 24,5 30,18 44,18"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
    ),
  },
  {
    id: 'breakpoint',
    label: 'Breakpoint',
    icon: (
      <svg viewBox="0 0 48 24" className="h-6 w-12" fill="none" aria-hidden="true">
        <polyline
          points="4,19 37,7 37,19"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <line
          x1="37"
          y1="5"
          x2="37"
          y2="20"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
        />
      </svg>
    ),
  },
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
              'flex flex-col items-center justify-center gap-1.5 rounded-lg border px-3 py-3 text-xs transition-colors disabled:cursor-not-allowed disabled:opacity-60',
              isSelected
                ? 'border-primary bg-primary/[0.04] font-medium text-foreground'
                : 'border-border bg-background text-muted-foreground hover:bg-muted/40 hover:text-foreground',
            )}
          >
            <span className="text-primary">{pattern.icon}</span>
            <span>{pattern.label}</span>
          </button>
        );
      })}
    </div>
  );
}
