package mlab

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	v2 "github.com/m-lab/locate/api/v2"
	ndt7 "github.com/m-lab/ndt7-client-go"
	"github.com/m-lab/ndt7-client-go/spec"

	"github.com/raknoel/speedtest-tui/internal/domain"
	"github.com/raknoel/speedtest-tui/internal/provider"
)

type Provider struct {
	clientName    string
	clientVersion string
	timeout       time.Duration
}

func New(clientName, clientVersion string) Provider {
	return Provider{
		clientName:    clientName,
		clientVersion: clientVersion,
		timeout:       45 * time.Second,
	}
}

func (p Provider) ID() string   { return "mlab-ndt7" }
func (p Provider) Name() string { return "M-Lab NDT7" }

func (p Provider) ListServers(context.Context) ([]domain.Server, error) {
	return nil, provider.ErrServerListingUnsupported
}

func (p Provider) Run(ctx context.Context, options provider.Options) (<-chan domain.Event, error) {
	timeout := p.timeout
	if options.Timeout > 0 {
		timeout = options.Timeout
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	ch := make(chan domain.Event, 32)

	client := ndt7.NewClient(p.clientName, p.clientVersion)
	if options.Server != "" {
		client.Server = options.Server
	}

	go func() {
		defer cancel()
		defer close(ch)

		result := domain.RunResult{
			ID:               strconv.FormatInt(time.Now().UnixNano(), 10),
			ProviderID:       p.ID(),
			ProviderName:     p.Name(),
			StartedAt:        time.Now().UTC(),
			Status:           domain.StatusRunning,
			SupportsDownload: true,
			SupportsUpload:   true,
			Diagnostics:      map[string]string{},
		}

		ch <- domain.Event{Kind: domain.EventStage, Stage: domain.StageDiscover, At: time.Now().UTC(), Message: "discovering nearby M-Lab server"}

		if options.Server != "" {
			client.Server = options.Server
			result.Server = domain.Server{
				ID:       options.Server,
				Name:     "M-Lab Manual",
				Location: "manual",
				Host:     options.Server,
			}
		} else {
			target, err := resolveTarget(runCtx, client)
			if err != nil {
				failRun(ch, &result, err)
				return
			}
			client.Locate = staticLocator{target: target}
			result.Server = domain.Server{
				ID:       target.Hostname,
				Name:     "M-Lab Auto",
				Location: formatTargetLocation(target.Location),
				Host:     target.Hostname,
			}
		}

		ch <- domain.Event{Kind: domain.EventStage, Stage: domain.StageLatency, At: time.Now().UTC(), Message: "probing server latency"}
		if latency, err := probeLatency(runCtx, result.Server.Host); err == nil {
			result.Latency = latency
			ch <- domain.Event{
				Kind:    domain.EventInfo,
				Stage:   domain.StageLatency,
				At:      time.Now().UTC(),
				Message: fmt.Sprintf("latency %s", domain.FormatLatency(latency)),
				Result:  &result,
			}
		} else {
			result.Diagnostics["latency_probe_error"] = err.Error()
		}

		// Split remaining time equally between download and upload
		elapsed := time.Since(result.StartedAt)
		perDirection := max((timeout-elapsed)/2, 3*time.Second)

		dlCtx, dlCancel := context.WithTimeout(runCtx, perDirection)
		downloadCh, err := client.StartDownload(dlCtx)
		if err != nil {
			dlCancel()
			failRun(ch, &result, err)
			return
		}

		ch <- domain.Event{Kind: domain.EventStage, Stage: domain.StageDownload, At: time.Now().UTC(), Message: "running download measurement"}
		for sample := range downloadCh {
			if ev, ok := measurementEvent(domain.StageDownload, sample, false); ok {
				result.DownloadMbps = ev.Sample.Mbps
				result.Samples = append(result.Samples, *ev.Sample)
				ch <- ev
			}
		}
		dlCancel()

		uploadCh, err := client.StartUpload(runCtx)
		if err != nil {
			failRun(ch, &result, err)
			return
		}

		ch <- domain.Event{Kind: domain.EventStage, Stage: domain.StageUpload, At: time.Now().UTC(), Message: "running upload measurement"}
		for sample := range uploadCh {
			if ev, ok := measurementEvent(domain.StageUpload, sample, false); ok {
				result.UploadMbps = ev.Sample.Mbps
				result.Samples = append(result.Samples, *ev.Sample)
				ch <- ev
			}
		}

		results := client.Results()
		if latest := results[spec.TestDownload]; latest != nil {
			if value, ok := measurementMbps(latest.Client); ok {
				result.DownloadMbps = value
			}
			if latest.ConnectionInfo != nil {
				result.Diagnostics["download_server_ip"] = latest.ConnectionInfo.Server
				result.Diagnostics["client_ip"] = latest.ConnectionInfo.Client
			}
		}
		if latest := results[spec.TestUpload]; latest != nil {
			if value, ok := measurementMbps(latest.Client); ok {
				result.UploadMbps = value
			}
		}

		if client.FQDN != "" {
			result.Server.ID = client.FQDN
			result.Server.Name = "M-Lab Auto"
			result.Server.Host = client.FQDN
		}
		result.FinishedAt = time.Now().UTC()
		result.Status = domain.StatusOK

		ch <- domain.Event{
			Kind:    domain.EventStage,
			Stage:   domain.StageDiagnostics,
			At:      time.Now().UTC(),
			Message: "collecting final diagnostics",
			Result:  &result,
		}
		ch <- domain.Event{
			Kind:    domain.EventCompleted,
			Stage:   domain.StageComplete,
			At:      time.Now().UTC(),
			Message: "measurement complete",
			Result:  &result,
		}
	}()

	return ch, nil
}

func failRun(ch chan<- domain.Event, result *domain.RunResult, err error) {
	result.Status = domain.StatusFailed
	result.Error = err.Error()
	result.FinishedAt = time.Now().UTC()
	ch <- domain.Event{
		Kind:    domain.EventFailed,
		Stage:   domain.StageComplete,
		At:      time.Now().UTC(),
		Message: "measurement failed",
		Result:  result,
		Err:     err,
	}
}

func measurementEvent(stage domain.Stage, measurement spec.Measurement, includeRTT bool) (domain.Event, bool) {
	mbps, ok := measurementMbps(measurement)
	if !ok {
		return domain.Event{}, false
	}

	sample := domain.Sample{
		Stage:     stage,
		At:        time.Now().UTC(),
		Mbps:      mbps,
		Elapsed:   measurementElapsed(measurement),
		Direction: string(measurement.Test),
	}
	if includeRTT {
		sample.RTT = measurementRTT(measurement)
	}

	return domain.Event{
		Kind:    domain.EventSample,
		Stage:   stage,
		At:      sample.At,
		Message: fmt.Sprintf("%s %.2f Mbps", stage, mbps),
		Sample:  &sample,
	}, true
}

func resolveTarget(ctx context.Context, client *ndt7.Client) (v2.Target, error) {
	targets, err := client.Locate.Nearest(ctx, "ndt/ndt7")
	if err != nil {
		return v2.Target{}, err
	}
	if len(targets) == 0 {
		return v2.Target{}, fmt.Errorf("locate returned no ndt7 targets")
	}

	serviceURL, ok := targets[0].URLs[client.Scheme+":///ndt/v7/download"]
	if !ok || serviceURL == "" {
		return v2.Target{}, fmt.Errorf("locate target did not include a download url")
	}

	if _, err := url.Parse(serviceURL); err != nil {
		return v2.Target{}, err
	}

	return targets[0], nil
}

func probeLatency(ctx context.Context, server string) (time.Duration, error) {
	address := server
	if _, _, err := net.SplitHostPort(server); err != nil {
		address = net.JoinHostPort(server, "443")
	}

	dialer := net.Dialer{Timeout: 3 * time.Second}
	started := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()

	return time.Since(started), nil
}

type staticLocator struct {
	target v2.Target
}

func (s staticLocator) Nearest(context.Context, string) ([]v2.Target, error) {
	return []v2.Target{s.target}, nil
}

func formatTargetLocation(location *v2.Location) string {
	if location == nil {
		return "auto-selected"
	}
	switch {
	case location.City != "" && location.Country != "":
		return location.City + ", " + location.Country
	case location.City != "":
		return location.City
	case location.Country != "":
		return location.Country
	default:
		return "auto-selected"
	}
}

func measurementMbps(measurement spec.Measurement) (float64, bool) {
	if measurement.AppInfo == nil {
		return 0, false
	}

	elapsedMicros := float64(measurement.AppInfo.ElapsedTime)
	if elapsedMicros <= 0 {
		return 0, false
	}

	mbps := (float64(measurement.AppInfo.NumBytes) * 8) / elapsedMicros
	return mbps, true
}

func measurementElapsed(measurement spec.Measurement) time.Duration {
	if measurement.AppInfo == nil {
		return 0
	}
	return time.Duration(measurement.AppInfo.ElapsedTime) * time.Microsecond
}

func measurementRTT(measurement spec.Measurement) time.Duration {
	if measurement.TCPInfo == nil || measurement.TCPInfo.RTT == 0 {
		return 0
	}
	return time.Duration(measurement.TCPInfo.RTT) * time.Microsecond
}
