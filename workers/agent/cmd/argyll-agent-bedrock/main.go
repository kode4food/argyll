package main

import (
	"log/slog"
	"os"

	"github.com/argyll-systems/argyll/engine/pkg/log"
	"github.com/argyll-systems/argyll/workers/agent/cmd/argyll-agent-bedrock/internal/bedrock"
	"github.com/argyll-systems/argyll/workers/agent/internal/worker"
)

const exitFailed = 1

func main() {
	cfg, p, err := bedrock.LoadConfig()
	if err != nil {
		slog.Error("Invalid configuration", log.Error(err))
		os.Exit(exitFailed)
	}
	if err := worker.Serve(cfg, p); err != nil {
		slog.Error("Agent worker stopped", log.Error(err))
		os.Exit(exitFailed)
	}
}
