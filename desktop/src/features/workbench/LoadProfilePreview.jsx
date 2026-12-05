const PATTERN_LABELS = {
  constant: 'Constant',
  ramp: 'Ramp',
  step: 'Step',
  spike: 'Spike',
  breakpoint: 'Breakpoint',
};

function num(value, fallback = 0) {
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : fallback;
}

function fmtRate(value) {
  return `${Math.round(value).toLocaleString()} req/s`;
}

function fmtSeconds(value) {
  return `${Math.round(value)}s`;
}

function buildStepStats({ startRps, stepRps, stepDurationS, durationS, maxRps = Infinity }) {
  const stepDur = Math.max(0.5, stepDurationS);
  let t = 0;
  let current = startRps;
  let peak = startRps;
  let finalRps = startRps;
  let totalRequests = 0;
  let steps = 0;

  while (t < durationS) {
    const segEnd = Math.min(durationS, t + stepDur);
    const capped = Math.min(maxRps, current);
    peak = Math.max(peak, capped);
    finalRps = capped;
    totalRequests += capped * (segEnd - t);
    t = segEnd;
    current += stepRps;
    steps += 1;
  }

  return { peak, finalRps, estRequests: totalRequests, steps: Math.max(1, steps) };
}

function computeProfile(values) {
  const patternType = values?.patternType ?? 'constant';
  const durationS = Math.max(1, num(values?.duration_s, 60));

  switch (patternType) {
    case 'ramp': {
      const start = num(values?.ramp?.start_rps, 10);
      const end = num(values?.ramp?.end_rps, 500);
      return {
        label: PATTERN_LABELS.ramp,
        description: `Linearly ramps from ${fmtRate(start)} to ${fmtRate(end)} over ${fmtSeconds(durationS)}.`,
        peak: Math.max(start, end),
        estRequests: ((start + end) / 2) * durationS,
        isApproximate: false,
      };
    }

    case 'step': {
      const startRps = num(values?.step?.start_rps, 50);
      const stepRps = num(values?.step?.step_rps, 50);
      const stepDurationS = num(values?.step?.step_duration_s, 10);
      const result = buildStepStats({ startRps, stepRps, stepDurationS, durationS });
      return {
        label: PATTERN_LABELS.step,
        description: `Starts at ${fmtRate(startRps)}, +${Math.round(stepRps).toLocaleString()} req/s every ${fmtSeconds(stepDurationS)} (${result.steps} ${result.steps === 1 ? 'step' : 'steps'}).`,
        peak: result.peak,
        estRequests: result.estRequests,
        isApproximate: false,
      };
    }

    case 'spike': {
      const base = num(values?.spike?.base_rps, 50);
      const spike = num(values?.spike?.spike_rps, 500);
      const at = Math.min(durationS, num(values?.spike?.spike_at_s, 20));
      const spikeDur = Math.min(durationS - at, num(values?.spike?.spike_duration_s, 5));
      const description =
        spikeDur > 0
          ? `Runs at ${fmtRate(base)}, bursting to ${fmtRate(spike)} at ${fmtSeconds(at)} for ${fmtSeconds(spikeDur)}.`
          : `Runs at ${fmtRate(base)} (spike window falls outside ${fmtSeconds(durationS)}).`;

      return {
        label: PATTERN_LABELS.spike,
        description,
        peak: spikeDur > 0 ? Math.max(base, spike) : base,
        estRequests: base * (durationS - spikeDur) + spike * spikeDur,
        isApproximate: false,
      };
    }

    case 'breakpoint': {
      const startRps = num(values?.breakpoint?.start_rps, 50);
      const stepRps = num(values?.breakpoint?.step_rps, 50);
      const stepDurationS = num(values?.breakpoint?.step_duration_s, 10);
      const maxRps = Math.max(1, num(values?.breakpoint?.max_rps, 5000));
      const result = buildStepStats({ startRps, stepRps, stepDurationS, durationS, maxRps });
      return {
        label: PATTERN_LABELS.breakpoint,
        description: `Steps from ${fmtRate(startRps)} (+${Math.round(stepRps).toLocaleString()} req/s every ${fmtSeconds(stepDurationS)}) up to ${fmtRate(maxRps)}.`,
        peak: result.peak,
        estRequests: result.estRequests,
        isApproximate: true,
      };
    }

    case 'constant':
    default: {
      const rps = num(values?.constant?.rps, 100);
      return {
        label: PATTERN_LABELS.constant,
        description: `Steady ${fmtRate(rps)} for ${fmtSeconds(durationS)}.`,
        peak: rps,
        estRequests: rps * durationS,
        isApproximate: false,
      };
    }
  }
}

export function LoadProfilePreview({ values }) {
  const durationS = Math.max(1, num(values?.duration_s, 60));
  const { label, description, peak, estRequests, isApproximate } = computeProfile(values);
  const avgRps = estRequests / durationS;

  return (
    <div className="space-y-3" aria-label="Configured load profile">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-foreground">Load profile</span>
        <span className="text-xs text-muted-foreground">{label}</span>
      </div>

      <p className="text-xs leading-relaxed text-muted-foreground">{description}</p>

      <div className="space-y-1.5 border-t pt-2.5 text-xs">
        <div className="flex items-center justify-between gap-2">
          <span className="text-muted-foreground">Duration</span>
          <span className="font-medium text-foreground tabular-nums">{fmtSeconds(durationS)}</span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <span className="text-muted-foreground">Avg rate</span>
          <span className="font-medium text-foreground tabular-nums">
            {isApproximate ? '~' : ''}
            {fmtRate(avgRps)}
          </span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <span className="text-muted-foreground">Peak</span>
          <span className="font-medium text-foreground tabular-nums">{fmtRate(peak)}</span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <span className="text-muted-foreground">Est. requests</span>
          <span className="font-medium text-foreground tabular-nums">
            {isApproximate ? '~' : ''}
            {Math.round(estRequests).toLocaleString()}
          </span>
        </div>
      </div>
    </div>
  );
}
