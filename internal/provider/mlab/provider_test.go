package mlab

import (
	"context"
	"net"
	"testing"

	v2 "github.com/m-lab/locate/api/v2"
	ndt7 "github.com/m-lab/ndt7-client-go"
	"github.com/m-lab/ndt7-client-go/spec"

	"github.com/raknoel/speedtest-tui/internal/domain"
)

func TestMeasurementMbps(t *testing.T) {
	t.Parallel()

	measurement := spec.Measurement{
		AppInfo: &spec.AppInfo{
			ElapsedTime: 1_000_000,
			NumBytes:    12_500_000,
		},
	}

	got, ok := measurementMbps(measurement)
	if !ok {
		t.Fatal("measurementMbps() reported no value")
	}
	if got != 100 {
		t.Fatalf("measurementMbps() = %v", got)
	}
}

func TestMeasurementEventOmitsRTTWhenDisabled(t *testing.T) {
	t.Parallel()

	measurement := spec.Measurement{
		Test: spec.TestDownload,
		AppInfo: &spec.AppInfo{
			ElapsedTime: 1_000_000,
			NumBytes:    12_500_000,
		},
		TCPInfo: &spec.TCPInfo{},
	}

	event, ok := measurementEvent(domain.StageDownload, measurement, false)
	if !ok {
		t.Fatal("measurementEvent() reported no value")
	}
	if event.Sample.RTT != 0 {
		t.Fatalf("measurementEvent() RTT = %v, want 0", event.Sample.RTT)
	}
}

func TestResolveTargetUsesLocateTarget(t *testing.T) {
	t.Parallel()

	client := ndt7.NewClient("test", "dev")
	client.Locate = stubLocator{
		targets: []v2.Target{
			{Hostname: "mlab.example.net", URLs: map[string]string{
				"wss:///ndt/v7/download": "wss://mlab.example.net/ndt/v7/download",
			}},
		},
	}

	target, err := resolveTarget(context.Background(), client)
	if err != nil {
		t.Fatalf("resolveTarget() error = %v", err)
	}
	if target.Hostname != "mlab.example.net" {
		t.Fatalf("resolveTarget() hostname = %q", target.Hostname)
	}
}

func TestProbeLatencyUsesDefaultTLSPort(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error = %v", err)
	}
	defer func() { _ = ln.Close() }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err == nil {
			_ = conn.Close()
		}
	}()

	latency, err := probeLatency(context.Background(), ln.Addr().String())
	if err != nil {
		t.Fatalf("probeLatency() error = %v", err)
	}
	if latency <= 0 {
		t.Fatalf("probeLatency() = %v", latency)
	}
	<-done
}

type stubLocator struct {
	targets []v2.Target
	err     error
}

func (s stubLocator) Nearest(context.Context, string) ([]v2.Target, error) {
	return s.targets, s.err
}
