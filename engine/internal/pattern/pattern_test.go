package pattern

import (
	"testing"
	"time"
)

func TestConstant(t *testing.T) {
	p, err := NewConstant(250, 10*time.Second)
	if err != nil {
		t.Fatalf("NewConstant() error = %v", err)
	}
	if p.Duration() != 10*time.Second {
		t.Fatalf("Duration() = %s, want 10s", p.Duration())
	}

	tests := []struct {
		t    time.Duration
		want float64
	}{
		{t: -time.Second, want: 0},
		{t: 0, want: 250},
		{t: 5 * time.Second, want: 250},
		{t: 10 * time.Second, want: 0},
		{t: 12 * time.Second, want: 0},
	}

	for _, tc := range tests {
		if got := p.RateAt(tc.t); got != tc.want {
			t.Errorf("RateAt(%s) = %v, want %v", tc.t, got, tc.want)
		}
	}
}

