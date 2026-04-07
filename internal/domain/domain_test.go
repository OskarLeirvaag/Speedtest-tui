package domain

import (
	"testing"
	"time"
)

func TestFormatMbps(t *testing.T) {
	t.Parallel()

	if got := FormatMbps(123.456); got != "123.46 Mbps" {
		t.Fatalf("FormatMbps() = %q", got)
	}

	if got := FormatMbps(2450); got != "2.45 Gbps" {
		t.Fatalf("FormatMbps() high = %q", got)
	}
}

func TestFormatLatency(t *testing.T) {
	t.Parallel()

	if got := FormatLatency(1530 * time.Microsecond); got != "2ms" {
		t.Fatalf("FormatLatency() = %q", got)
	}

	if got := FormatLatency(0); got != "--" {
		t.Fatalf("FormatLatency(0) = %q", got)
	}
}

func TestSparkline(t *testing.T) {
	t.Parallel()

	if got := Sparkline([]float64{1, 2, 3, 4}, 4); got == "" {
		t.Fatal("Sparkline() returned empty string")
	}
}
