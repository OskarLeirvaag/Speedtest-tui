package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/raknoel/speedtest-tui/internal/domain"
	"github.com/raknoel/speedtest-tui/internal/history"
	"github.com/raknoel/speedtest-tui/internal/provider"
	"github.com/raknoel/speedtest-tui/internal/provider/mlab"
	"github.com/raknoel/speedtest-tui/internal/tui"
)

const (
	appName    = "speedtest-tui"
	appVersion = "0.1.0"
)

type App struct {
	provider provider.Provider
	store    *history.Store
}

func New() App {
	return App{
		provider: mlab.New(appName, appVersion),
	}
}

func (a App) Run(ctx context.Context, args []string) int {
	store, err := a.ensureStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "history store failed: %v\n", err)
		return 1
	}
	a.store = store
	defer func() { _ = a.store.Close() }()

	command := "run"
	if len(args) > 0 {
		command = args[0]
	}

	switch command {
	case "run":
		return a.runCommand(ctx)
	case "history":
		return a.historyCommand(ctx)
	case "servers":
		return a.serversCommand(ctx)
	case "snapshot":
		return a.snapshotCommand(args[1:])
	case "help", "-h", "--help":
		a.printHelp()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", command)
		a.printHelp()
		return 2
	}
}

func (a App) ensureStore() (*history.Store, error) {
	if a.store != nil {
		return a.store, nil
	}

	store, err := history.OpenDefault()
	if err == nil {
		return store, nil
	}

	return history.Open(filepath.Join(os.TempDir(), "speedtest-tui-history.sqlite"))
}

func (a App) runCommand(ctx context.Context) int {
	_ = ctx
	result, err, printOnExit := tui.Run(a.provider)
	if err != nil && result.ID == "" {
		fmt.Fprintf(os.Stderr, "run failed: %v\n", err)
		return 1
	}

	if result.ID != "" {
		if err := a.store.Save(context.Background(), result); err != nil {
			fmt.Fprintf(os.Stderr, "persist failed: %v\n", err)
			return 1
		}
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "run completed with errors: %v\n", err)
		return 1
	}

	if printOnExit {
		printResult(result)
	}
	return 0
}

func (a App) historyCommand(ctx context.Context) int {
	results, err := a.store.List(ctx, 10)
	if err != nil {
		fmt.Fprintf(os.Stderr, "history failed: %v\n", err)
		return 1
	}
	if len(results) == 0 {
		fmt.Println("history is empty")
		return 0
	}

	for _, result := range results {
		fmt.Printf(
			"%s  down=%-10s up=%-10s latency=%-8s provider=%s samples=%d\n",
			result.FinishedAt.Format(time.RFC3339),
			domain.FormatMbps(result.DownloadMbps),
			domain.FormatMbps(result.UploadMbps),
			domain.FormatLatency(result.Latency),
			result.ProviderName,
			len(result.Samples),
		)
	}
	return 0
}

func (a App) serversCommand(ctx context.Context) int {
	servers, err := a.provider.ListServers(ctx)
	if err != nil {
		if errors.Is(err, provider.ErrServerListingUnsupported) {
			fmt.Printf("%s does not expose a preflight server list; it auto-selects a server at run time.\n", a.provider.Name())
			return 0
		}
		fmt.Fprintf(os.Stderr, "servers failed: %v\n", err)
		return 1
	}
	if len(servers) == 0 {
		fmt.Println("no servers available")
		return 0
	}
	for _, server := range servers {
		fmt.Printf("%s\t%s\t%s\n", server.Name, server.Location, server.Host)
	}
	return 0
}

func (a App) printHelp() {
	fmt.Println(strings.TrimSpace(`
usage: speedtest-tui [run|history|servers|snapshot]

run       launch the Bubble Tea speed test UI
history   print recent local runs
servers   describe the active backend's server discovery behavior
snapshot  print a plain UTF-8 frame for sharing in chat
`))
}

func (a App) snapshotCommand(args []string) int {
	state := "running"
	if len(args) > 0 {
		state = args[0]
	}

	fmt.Println(tui.Snapshot(state, 120, 34))
	return 0
}

func printResult(result domain.RunResult) {
	fmt.Printf(
		"result: down=%s up=%s latency=%s provider=%s server=%s\n",
		domain.FormatMbps(result.DownloadMbps),
		domain.FormatMbps(result.UploadMbps),
		domain.FormatLatency(result.Latency),
		result.ProviderName,
		result.Server.Host,
	)
}
