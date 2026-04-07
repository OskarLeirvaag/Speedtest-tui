package provider

import (
	"context"
	"errors"
	"time"

	"github.com/raknoel/speedtest-tui/internal/domain"
)

var ErrServerListingUnsupported = errors.New("provider does not expose a server list")

type Options struct {
	Server  string
	Timeout time.Duration
}

type Provider interface {
	ID() string
	Name() string
	ListServers(ctx context.Context) ([]domain.Server, error)
	Run(ctx context.Context, options Options) (<-chan domain.Event, error)
}
