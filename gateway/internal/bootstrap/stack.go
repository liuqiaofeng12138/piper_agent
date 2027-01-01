package bootstrap

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"piper_agent/gateway/internal/app"
	"piper_agent/gateway/internal/config"
)

// RunAll 启动内嵌网页采集 Worker、Piper Runtime 与 HTTP 网关。
func RunAll(configPath string, gatewayListen string) error {
	configPath = filepath.Clean(configPath)
	absConfig, err := filepath.Abs(configPath)
	if err != nil {
		return err
	}

	gwCfg, err := config.Load(absConfig)
	if err != nil {
		return fmt.Errorf("gateway config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gwErr := make(chan error, 1)
	go func() {
		gwErr <- app.StartHTTP(gwCfg, gatewayListen, absConfig, RepoRoot(absConfig))
	}()

	select {
	case <-ctx.Done():
		log.Printf("shutting down...")
		return nil
	case err := <-gwErr:
		return fmt.Errorf("gateway exited: %w", err)
	}
}

// RepoRoot 根据配置文件路径推断仓库根目录。
func RepoRoot(configPath string) string {
	return findRepoRoot(configPath)
}

func findRepoRoot(configPath string) string {
	dir := filepath.Dir(configPath)
	for i := 0; i < 6; i++ {
		if fileExists(filepath.Join(dir, "go.work")) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return filepath.Dir(filepath.Dir(configPath))
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
