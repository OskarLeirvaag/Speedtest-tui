package history

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/raknoel/speedtest-tui/internal/domain"
)

func TestStoreSaveAndList(t *testing.T) {
	t.Parallel()

	store, err := Open(filepath.Join(t.TempDir(), "history.sqlite"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = store.Close() }()

	result := domain.RunResult{
		ID:           "run-1",
		ProviderID:   "test",
		ProviderName: "Test",
		Server:       domain.Server{Name: "srv", Location: "here", Host: "srv.local"},
		StartedAt:    time.Now().Add(-2 * time.Second).UTC(),
		FinishedAt:   time.Now().UTC(),
		Status:       domain.StatusOK,
		DownloadMbps: 100,
		UploadMbps:   50,
		Samples: []domain.Sample{
			{Stage: domain.StageDownload, At: time.Now().UTC(), Mbps: 100, Direction: "download"},
		},
	}
	if err := store.Save(context.Background(), result); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	results, err := store.List(context.Background(), 10)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("List() len = %d", len(results))
	}
	if len(results[0].Samples) != 1 {
		t.Fatalf("List() sample len = %d", len(results[0].Samples))
	}
}
