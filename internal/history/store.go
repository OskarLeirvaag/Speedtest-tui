package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"github.com/raknoel/speedtest-tui/internal/domain"
)

type Store struct {
	db *sql.DB
}

func OpenDefault() (*Store, error) {
	baseDir, err := os.UserCacheDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user cache dir: %w", err)
	}

	dir := filepath.Join(baseDir, "speedtest-tui")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}

	return Open(filepath.Join(dir, "history.sqlite"))
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	store := &Store{db: db}
	if err := store.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Save(ctx context.Context, result domain.RunResult) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	diagnostics, err := json.Marshal(result.Diagnostics)
	if err != nil {
		return fmt.Errorf("marshal diagnostics: %w", err)
	}

	_, err = tx.ExecContext(
		ctx,
		`insert into runs (
			id, provider_id, provider_name, server_name, server_location, server_host,
			started_at, finished_at, status, error, download_mbps, upload_mbps, latency_ns, diagnostics_json
		) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		result.ID, result.ProviderID, result.ProviderName, result.Server.Name, result.Server.Location, result.Server.Host,
		result.StartedAt.UTC(), result.FinishedAt.UTC(), result.Status, result.Error, result.DownloadMbps, result.UploadMbps, int64(result.Latency), string(diagnostics),
	)
	if err != nil {
		return fmt.Errorf("insert run: %w", err)
	}

	for index, sample := range downsample(result.Samples, 60) {
		_, err = tx.ExecContext(
			ctx,
			`insert into samples (run_id, sample_index, stage, sample_at, elapsed_ns, mbps, rtt_ns, direction)
			 values (?, ?, ?, ?, ?, ?, ?, ?)`,
			result.ID, index, sample.Stage, sample.At.UTC(), int64(sample.Elapsed), sample.Mbps, int64(sample.RTT), sample.Direction,
		)
		if err != nil {
			return fmt.Errorf("insert sample: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (s *Store) List(ctx context.Context, limit int) ([]domain.RunResult, error) {
	if limit <= 0 {
		limit = 20
	}

	rows, err := s.db.QueryContext(
		ctx,
		`select id, provider_id, provider_name, server_name, server_location, server_host,
		        started_at, finished_at, status, error, download_mbps, upload_mbps, latency_ns, diagnostics_json
		   from runs
		  order by finished_at desc
		  limit ?`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query runs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var results []domain.RunResult
	for rows.Next() {
		var result domain.RunResult
		var startedAt time.Time
		var finishedAt time.Time
		var latencyNS int64
		var diagnosticsJSON string
		if err := rows.Scan(
			&result.ID, &result.ProviderID, &result.ProviderName, &result.Server.Name, &result.Server.Location, &result.Server.Host,
			&startedAt, &finishedAt, &result.Status, &result.Error, &result.DownloadMbps, &result.UploadMbps, &latencyNS, &diagnosticsJSON,
		); err != nil {
			return nil, fmt.Errorf("scan run: %w", err)
		}
		result.StartedAt = startedAt
		result.FinishedAt = finishedAt
		result.Latency = time.Duration(latencyNS)
		if diagnosticsJSON != "" {
			_ = json.Unmarshal([]byte(diagnosticsJSON), &result.Diagnostics)
		}
		result.Samples, err = s.samplesForRun(ctx, result.ID)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	return results, rows.Err()
}

func (s *Store) samplesForRun(ctx context.Context, runID string) ([]domain.Sample, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`select stage, sample_at, elapsed_ns, mbps, rtt_ns, direction
		   from samples where run_id = ? order by sample_index asc`,
		runID,
	)
	if err != nil {
		return nil, fmt.Errorf("query samples: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.Sample
	for rows.Next() {
		var sample domain.Sample
		var at time.Time
		var elapsedNS int64
		var rttNS int64
		if err := rows.Scan(&sample.Stage, &at, &elapsedNS, &sample.Mbps, &rttNS, &sample.Direction); err != nil {
			return nil, fmt.Errorf("scan sample: %w", err)
		}
		sample.At = at
		sample.Elapsed = time.Duration(elapsedNS)
		sample.RTT = time.Duration(rttNS)
		out = append(out, sample)
	}
	return out, rows.Err()
}

func (s *Store) migrate() error {
	schema := `
create table if not exists runs (
	id text primary key,
	provider_id text not null,
	provider_name text not null,
	server_name text not null,
	server_location text not null,
	server_host text not null,
	started_at timestamp not null,
	finished_at timestamp not null,
	status text not null,
	error text not null,
	download_mbps real not null,
	upload_mbps real not null,
	latency_ns integer not null,
	diagnostics_json text not null
);

create table if not exists samples (
	run_id text not null,
	sample_index integer not null,
	stage text not null,
	sample_at timestamp not null,
	elapsed_ns integer not null,
	mbps real not null,
	rtt_ns integer not null,
	direction text not null,
	primary key (run_id, sample_index)
);`

	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}

func downsample(samples []domain.Sample, limit int) []domain.Sample {
	if len(samples) <= limit || limit <= 0 {
		out := make([]domain.Sample, len(samples))
		copy(out, samples)
		return out
	}

	out := make([]domain.Sample, 0, limit)
	step := float64(len(samples)) / float64(limit)
	for i := 0; i < limit; i++ {
		index := int(float64(i) * step)
		if index >= len(samples) {
			index = len(samples) - 1
		}
		out = append(out, samples[index])
	}
	return out
}
