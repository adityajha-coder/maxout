const SVG_WIDTH = 240;
const SVG_HEIGHT = 80;
const PAD_TOP = 6;
const PAD_BOTTOM = 4;

function num(value, fallback = 0) {
  const parsed = Number(value);
  return Number.isFinite(parsed) && parsed >= 0 ? parsed : fallback;
}

function buildStepProfile({ startRps, stepRps, stepDurationS, durationS, maxRps = Infinity }) {
  const stepDur = Math.max(0.5, stepDurationS);
  const points = [];
  let t = 0;
  let current = startRps;
  let peak = startRps;
  let totalRequests = 0;

  while (t < durationS) {
    const segEnd = Math.min(durationS, t + stepDur);
    const capped = Math.min(maxRps, current);
    points.push({ t, rps: capped });
    points.push({ t: segEnd, rps: capped });
    peak = Math.max(peak, capped);
    totalRequests += capped * (segEnd - t);
    t = segEnd;
    current += stepRps;
  }

  if (points.length === 0) {
    points.push({ t: 0, rps: startRps }, { t: durationS, rps: startRps });
  }

  return { points, peak, estRequests: totalRequests };
}

function computeProfile(values) {
  const patternType = values?.patternType ?? 'constant';
  const durationS = Math.max(1, num(values?.duration_s, 60));

  switch (patternType) {
    case 'ramp': {
      const start = num(values?.ramp?.start_rps, 10);
      const end = num(values?.ramp?.end_rps, 500);
      return {
        points: [
          { t: 0, rps: start },
          { t: durationS, rps: end },
        ],
        peak: Math.max(start, end),
        estRequests: ((start + end) / 2) * durationS,
        isApproximate: false,
      };
    }

    case 'step': {
      const result = buildStepProfile({
        startRps: num(values?.step?.start_rps, 50),
        stepRps: num(values?.step?.step_rps, 50),
        stepDurationS: num(values?.step?.step_duration_s, 10),
        durationS,
      });
      return { ...result, isApproximate: false };
    }

    case 'spike': {
      const base = num(values?.spike?.base_rps, 50);
      const spike = num(values?.spike?.spike_rps, 500);
      const at = Math.min(durationS, num(values?.spike?.spike_at_s, 20));
      const spikeDur = Math.min(durationS - at, num(values?.spike?.spike_duration_s, 5));
      const end = at + spikeDur;
      const edge = Math.min(0.6, durationS * 0.015);
      const points = [{ t: 0, rps: base }];

      if (spikeDur > 0) {
        points.push({ t: Math.max(0, at - edge), rps: base });
        points.push({ t: at, rps: spike });
        points.push({ t: end, rps: spike });
        points.push({ t: Math.min(durationS, end + edge), rps: base });
      }
      points.push({ t: durationS, rps: base });

      return {
        points,
        peak: Math.max(base, spike),
        estRequests: base * (durationS - spikeDur) + spike * spikeDur,
        isApproximate: false,
      };
    }

    case 'breakpoint': {
      const maxRps = Math.max(1, num(values?.breakpoint?.max_rps, 5000));
      const result = buildStepProfile({
        startRps: num(values?.breakpoint?.start_rps, 50),
        stepRps: num(values?.breakpoint?.step_rps, 50),
        stepDurationS: num(values?.breakpoint?.step_duration_s, 10),
        durationS,
        maxRps,
      });
      return { ...result, isApproximate: true };
    }

    case 'constant':
    default: {
      const rps = num(values?.constant?.rps, 100);
      return {
        points: [
          { t: 0, rps },
          { t: durationS, rps },
        ],
        peak: rps,
        estRequests: rps * durationS,
        isApproximate: false,
      };
    }
  }
}

export function LoadProfilePreview({ values }) {
  const durationS = Math.max(1, num(values?.duration_s, 60));
  const { points, peak, estRequests, isApproximate } = computeProfile(values);

  const yMax = Math.max(1, peak * 1.1);
  const usableHeight = SVG_HEIGHT - PAD_TOP - PAD_BOTTOM;

  const toX = (t) => (Math.min(durationS, Math.max(0, t)) / durationS) * SVG_WIDTH;
  const toY = (rps) => PAD_TOP + usableHeight - (Math.max(0, rps) / yMax) * usableHeight;

  const linePoints = points.map((p) => `${toX(p.t).toFixed(1)},${toY(p.rps).toFixed(1)}`).join(' ');
  const baselineY = (SVG_HEIGHT - PAD_BOTTOM).toFixed(1);
  const areaPoints = `0,${baselineY} ${linePoints} ${SVG_WIDTH},${baselineY}`;

  return (
    <div className="space-y-3">
      <div className="text-xs font-medium text-foreground">Load profile</div>

      <div className="space-y-1">
        <svg
          viewBox={`0 0 ${SVG_WIDTH} ${SVG_HEIGHT}`}
          className="h-20 w-full overflow-visible"
          role="img"
          aria-label="Configured load profile"
        >
          {[0.25, 0.5, 0.75, 1].map((fraction) => {
            const y = PAD_TOP + usableHeight * fraction;
            return (
              <line
                key={fraction}
                x1="0"
                y1={y}
                x2={SVG_WIDTH}
                y2={y}
                stroke="hsl(var(--border))"
                strokeWidth="1"
              />
            );
          })}
          <polygon points={areaPoints} fill="hsl(var(--primary) / 0.1)" />
          <polyline
            points={linePoints}
            fill="none"
            stroke="hsl(var(--primary))"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>

        <div className="flex items-center justify-between text-[11px] text-muted-foreground tabular-nums">
          <span>0s</span>
          <span>{Math.round(durationS)}s</span>
        </div>
      </div>

      <div className="space-y-1.5 pt-1 text-xs">
        <div className="flex items-center justify-between gap-2">
          <span className="text-muted-foreground">Peak</span>
          <span className="font-medium text-foreground tabular-nums">
            {Math.round(peak).toLocaleString()} req/s
          </span>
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
