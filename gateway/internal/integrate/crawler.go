package integrate

import (
	"fmt"

	"piper_agent/gateway/internal/crawlerworker"
	"piper_agent/runtime/pkg/embed"
)

// StartCrawler starts the embedded Runtime and the sole in-process worker.
func StartCrawler(configPath, repoRoot string) (*crawlerworker.Worker, error) {
	rt, err := embed.Start(configPath)
	if err != nil {
		return nil, fmt.Errorf("runtime embed: %w", err)
	}
	return crawlerworker.New(configPath, repoRoot, rt)
}
