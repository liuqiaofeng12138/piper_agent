// Package runtime implements the in-process lifecycle for crawler runs.
package runtime

import (
	"context"
	"fmt"
	"path/filepath"

	"piper_agent/engine/agentruntime"
	"piper_agent/internal/config"
	"piper_agent/internal/runtime/mock"
	runtimev1 "piper_agent/internal/runtime/pb/runtime/v1"
)

// Services holds Runtime gRPC servicers for direct in-process calls (no network).
type Services struct {
	Template runtimev1.RuntimeTemplateServer
	Execute  runtimev1.RuntimeExecuteServer
	Meta     runtimev1.RuntimeMetaServer
	Data     runtimev1.RuntimeDataServer
}

// Start loads config and bootstraps Runtime inside the current process.
func Start(configPath string) (*Services, error) {
	cfg, err := config.LoadRuntime(configPath)
	if err != nil {
		return nil, err
	}
	if cfg.Mock {
		rt := mock.NewRuntime(cfg.MaxConcurrentRuns)
		return &Services{Template: rt, Execute: rt}, nil
	}
	if len(cfg.EngineYAML()) == 0 {
		return nil, fmt.Errorf("engine section required when mock=false")
	}
	configDir := filepath.Dir(cfg.ConfigPath)
	ctx := context.Background()
	svc, err := agentruntime.BootstrapFromYAML(ctx, cfg.EngineYAML(), configDir, agentruntime.Options{
		RelaxDeps:       cfg.RelaxDeps,
		SkipStorageWait: cfg.SkipStorageWait,
	})
	if err != nil {
		return nil, err
	}
	rt := NewRuntime(svc, cfg.MaxConcurrentRuns)
	return &Services{
		Template: rt,
		Execute:  rt,
		Meta:     rt,
		Data:     rt,
	}, nil
}
