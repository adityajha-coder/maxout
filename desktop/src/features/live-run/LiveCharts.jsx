import { useEffect, useRef, useState } from 'react';
import uPlot from 'uplot';
import 'uplot/dist/uPlot.min.css';
import { useRunStreamStore } from '@/store/run-stream-store';

function readThemePalette() {
  const styles = getComputedStyle(document.documentElement);
  const hsl = (name) => `hsl(${styles.getPropertyValue(name).trim()})`;
  return {
    primary: hsl('--chart-1'),
    foreground: hsl('--chart-2'),
    muted: hsl('--chart-3'),
    destructive: hsl('--chart-4'),
    border: hsl('--border'),
  };
}

function useDarkClassVersion() {
  const [version, setVersion] = useState(0);

  useEffect(() => {
    const observer = new MutationObserver(() => {
      setVersion((v) => v + 1);
    });
    observer.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class'],
    });
    return () => observer.disconnect();
  }, []);

  return version;
}

function UPlotPanel({ title, legend, buildSeries, selectData, yUnit = '', height = 190 }) {
  const containerRef = useRef(null);
  const plotRef = useRef(null);
  const themeVersion = useDarkClassVersion();

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const palette = readThemePalette();
    const width = Math.max(240, el.clientWidth);
    const initialData = selectData(useRunStreamStore.getState().series);

    const opts = {
      width,
      height,
      padding: [8, 12, 0, 0],
      legend: { show: false },
      cursor: { drag: { x: false, y: false } },
      scales: {
        x: { time: false },
      },
      axes: [
        {
          stroke: palette.muted,
          font: '11px "Geist Variable", sans-serif',
          grid: { stroke: palette.border, width: 1 },
          ticks: { stroke: palette.border, width: 1 },
          values: (_, splits) => splits.map((v) => `${Math.round(v)}s`),
        },
        {
          stroke: palette.muted,
          font: '11px "Geist Variable", sans-serif',
          size: 52,
          grid: { stroke: palette.border, width: 1 },
          ticks: { stroke: palette.border, width: 1 },
          values: (_, splits) => splits.map((v) => (yUnit ? `${v}${yUnit}` : String(v))),
        },
      ],
      series: [{ label: 'Time' }, ...buildSeries(palette)],
    };

    const u = new uPlot(opts, initialData, el);
    plotRef.current = u;

    const unsubscribe = useRunStreamStore.subscribe((state, prev) => {
      if (state.seq !== prev.seq) {
        u.setData(selectData(state.series));
      }
    });

    const ro = new ResizeObserver((entries) => {
      const nextWidth = entries[0]?.contentRect?.width;
      if (nextWidth && nextWidth > 0) {
        u.setSize({ width: Math.floor(nextWidth), height });
      }
    });
    ro.observe(el);

    return () => {
      ro.disconnect();
      unsubscribe();
      u.destroy();
      plotRef.current = null;
    };
  }, [buildSeries, selectData, yUnit, height, themeVersion]);

  return (
    <div className="space-y-2 border-b pb-4 last:border-b-0">
      <div className="flex items-center justify-between gap-4">
        <span className="text-xs font-medium text-foreground">{title}</span>
        <div className="flex items-center gap-4 text-xs text-muted-foreground">
          {legend.map((item) => (
            <span key={item.label} className="inline-flex items-center gap-1.5">
              <span
                className={`inline-block h-2 w-2 rounded-full ${item.dotClass}`}
                aria-hidden="true"
              />
              {item.label}
            </span>
          ))}
        </div>
      </div>
      <div ref={containerRef} className="w-full overflow-hidden" />
    </div>
  );
}

const buildRpsSeries = (palette) => [
  {
    label: 'Target',
    stroke: palette.muted,
    width: 1.5,
    dash: [4, 4],
    points: { show: false },
  },
  {
    label: 'Actual',
    stroke: palette.primary,
    width: 1.75,
    points: { show: false },
  },
];

const selectRpsData = (s) => [s.tSec, s.targetRps, s.actualRps];

const buildLatencySeries = (palette) => [
  { label: 'p50', stroke: palette.muted, width: 1.5, points: { show: false } },
  { label: 'p95', stroke: palette.foreground, width: 1.75, points: { show: false } },
  { label: 'p99', stroke: palette.primary, width: 1.5, points: { show: false } },
];

const selectLatencyData = (s) => [s.tSec, s.p50, s.p95, s.p99];

const buildErrorSeries = (palette) => [
  { label: 'Error %', stroke: palette.destructive, width: 1.75, points: { show: false } },
];

const selectErrorData = (s) => [s.tSec, s.errorRate];

export function LiveCharts() {
  return (
    <div className="space-y-5">
      <UPlotPanel
        title="Throughput (req/s)"
        legend={[
          { label: 'Target', dotClass: 'bg-muted-foreground' },
          { label: 'Actual', dotClass: 'bg-primary' },
        ]}
        buildSeries={buildRpsSeries}
        selectData={selectRpsData}
      />

      <UPlotPanel
        title="Latency (ms)"
        legend={[
          { label: 'p50', dotClass: 'bg-muted-foreground' },
          { label: 'p95', dotClass: 'bg-foreground' },
          { label: 'p99', dotClass: 'bg-primary' },
        ]}
        buildSeries={buildLatencySeries}
        selectData={selectLatencyData}
      />

      <UPlotPanel
        title="Error rate (%)"
        legend={[{ label: 'Errors', dotClass: 'bg-destructive' }]}
        buildSeries={buildErrorSeries}
        selectData={selectErrorData}
        yUnit="%"
        height={160}
      />
    </div>
  );
}

