package metrics

import (
	"testing"

	"github.com/maxout/engine/pkg/api"
)

func TestDownsampleSeries(t *testing.T) {
	if got := DownsampleSeries(nil, 10); len(got) != 0 {
		t.Fatalf("expected empty slice for nil input, got %d", len(got))
	}

	series := make([]api.Snapshot, 1000)
	for i := range series {
		p95 := 10.0
		if i == 420 {
			p95 = 750.0 // latency spike in the middle must survive downsampling
		}
		series[i] = api.Snapshot{
			TMS:         int64((i + 1) * 500),
			TargetRPS:   100,
			ActualRPS:   100,
			Total:       int64((i + 1) * 50),
			LatencyMS:   api.LatencyStats{Min: 2, Mean: 8, P95: p95, Max: p95},
			StatusCodes: map[int]int64{200: int64((i + 1) * 50)},
		}
	}

	got := DownsampleSeries(series, 100)
	if len(got) != 100 {
		t.Fatalf("len = %d, want 100", len(got))
	}
	if got[0].TMS != series[0].TMS {
		t.Fatalf("first point TMS = %d, want %d", got[0].TMS, series[0].TMS)
	}
	if got[len(got)-1].TMS != series[len(series)-1].TMS || got[len(got)-1].Total != series[len(series)-1].Total {
		t.Fatalf("last point not preserved: %+v", got[len(got)-1])
	}

	var sawSpike bool
	for i := 1; i < len(got); i++ {
		if got[i].TMS <= got[i-1].TMS {
			t.Fatalf("timestamps not strictly increasing at %d: %d <= %d", i, got[i].TMS, got[i-1].TMS)
		}
		if got[i].LatencyMS.P95 >= 750 {
			sawSpike = true
		}
	}
	if !sawSpike {
		t.Fatal("expected latency spike to be preserved after downsampling")
	}

	// Short series returned unchanged.
	short := DownsampleSeries(series[:5], 100)
	if len(short) != 5 {
		t.Fatalf("short len = %d, want 5", len(short))
	}
}
