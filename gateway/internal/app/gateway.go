package app

import (
	"log"
	"net/http"

	"piper_agent/gateway/internal/api"
	"piper_agent/gateway/internal/artifacts"
	"piper_agent/gateway/internal/auth"
	"piper_agent/gateway/internal/config"
	"piper_agent/gateway/internal/integrate"
	"piper_agent/gateway/internal/run"
	"piper_agent/gateway/internal/session"
)

// StartHTTP 启动 API 网关（阻塞）。configPath/repoRoot 用于仅网关模式下的内嵌采集（与 piper-serve 相同）。
func StartHTTP(cfg *config.Config, listenOverride, configPath, repoRoot string) error {
	worker, err := integrate.StartCrawler(configPath, repoRoot)
	if err != nil {
		return err
	}
	defer worker.Close()
	addr := cfg.Listen
	if listenOverride != "" {
		addr = listenOverride
	}

	var store session.Store
	switch cfg.Session.Driver {
	case "memory":
		store = session.NewMemoryStore()
	default:
		dbPath := session.ResolveSQLitePath(cfg.ConfigPath, cfg.Session.SQLitePath)
		sqliteStore, err := session.OpenSQLite(dbPath)
		if err != nil {
			return err
		}
		defer sqliteStore.Close()
		store = sqliteStore
		log.Printf("session store: sqlite %s", dbPath)
	}

	artifactsDir, err := artifacts.ResolveDir(cfg.ConfigPath, cfg.ArtifactsDir)
	if err != nil {
		return err
	}
	authSvc, err := auth.New(cfg.Auth)
	if err != nil {
		return err
	}
	deps := &api.Deps{
		Store:        store,
		Config:       cfg,
		Worker:       worker,
		Runs:         run.NewRegistry(),
		ArtifactsDir: artifactsDir,
		Auth:         authSvc,
	}
	handler := api.NewHandler(deps)

	log.Printf("piper-gateway listening on %s (embedded web_crawler, auth=%s)", addr, cfg.Auth.Mode)
	return http.ListenAndServe(addr, handler)
}
