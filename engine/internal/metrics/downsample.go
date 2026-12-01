package metrics

import (
	"maps"

	"github.com/maxout/engine/pkg/api"
)

// DefaultMaxSeriesPoints caps the number of snapshots stored in a final Summary.
const DefaultMaxSeriesPoints = 300

// DownsampleSeries reduces series to at most maxPoints snapshots while preserving
// the first/last points, cumulative counters, and peak latencies per bucket.
func DownsampleSeries(series []api.Snapshot, maxPoints int) []api.Snapshot {
	if len(series) == 0 {
		return []api.Snapshot{}
	}
	if maxPoints <= 0 || len(series) <= maxPoints {
		out := make([]api.Snapshot, len(series))
		for i, s := range series {
			out[i] = cloneSnapshot(s)
		}
		return out
	}
	if maxPoints == 1 {
		return []api.Snapshot{cloneSnapshot(series[len(series)-1])}
	}
	if maxPoints == 2 {
		return []api.Snapshot{
			cloneSnapshot(series[0]),
			cloneSnapshot(series[len(series)-1]),
		}
	}

	out := make([]api.Snapshot, 0, maxPoints)
	out = append(out, cloneSnapshot(series[0]))

	middle := series[1 : len(series)-1]
	buckets := maxPoints - 2
	for i := range buckets {
		start := i * len(middle) / buckets
		end := (i + 1) * len(middle) / buckets
		if end <= start {
			end = start + 1
		}
		out = append(out, mergeBucket(middle[start:end]))
	}

	out = append(out, cloneSnapshot(series[len(series)-1]))
	return out
}

func mergeBucket(bucket []api.Snapshot) api.Snapshot {
	last := cloneSnapshot(bucket[len(bucket)-1])
	var targetSum, actualSum, meanSum, errRateSum float64
	minLat := bucket[0].LatencyMS.Min
	p50, p90, p95, p99, maxLat := last.LatencyMS.P50, last.LatencyMS.P90, last.LatencyMS.P95, last.LatencyMS.P99, last.LatencyMS.Max
	maxWorkers := last.ActiveWorkers

	for _, s := range bucket {
		targetSum += s.TargetRPS
		actualSum += s.ActualRPS
		meanSum += s.LatencyMS.Mean
		errRateSum += s.ErrorRatePct
		if s.LatencyMS.Min < minLat {
			minLat = s.LatencyMS.Min
		}
		p50 = max(p50, s.LatencyMS.P50)
		p90 = max(p90, s.LatencyMS.P90)
		p95 = max(p95, s.LatencyMS.P95)
		p99 = max(p99, s.LatencyMS.P99)
		maxLat = max(maxLat, s.LatencyMS.Max)
		maxWorkers = max(maxWorkers, s.ActiveWorkers)
	}

	n := float64(len(bucket))
	last.TargetRPS = round2(targetSum / n)
	last.ActualRPS = round2(actualSum / n)
	last.ErrorRatePct = round2(errRateSum / n)
	last.ActiveWorkers = maxWorkers
	last.LatencyMS.Min = minLat
	last.LatencyMS.Mean = round2(meanSum / n)
	last.LatencyMS.P50 = p50
	last.LatencyMS.P90 = p90
	last.LatencyMS.P95 = p95
	last.LatencyMS.P99 = p99
	last.LatencyMS.Max = maxLat
	return last
}

func cloneSnapshot(s api.Snapshot) api.Snapshot {
	if s.StatusCodes != nil {
		s.StatusCodes = maps.Clone(s.StatusCodes)
	}
	return s
}
