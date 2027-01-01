package crawlerharness

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	ConfigPath string
	LLM        LLMConfig
	Harness    HarnessConfig
}

type LLMConfig struct {
	Model   string
	BaseURL string
	APIKey  string
}

type HarnessConfig struct {
	MaxSteps                 int
	RequireValidateBeforeRun bool
	MaxRunsPerSession        int
	SiteProbeMaxBytes        int
	SiteProbeTimeoutSeconds  float64
	AutoSaveTemplates        bool
}

func LoadConfig(configPath string) (Config, error) {
	cfg := Config{
		ConfigPath: configPath,
		Harness: HarnessConfig{
			MaxSteps:                 20,
			RequireValidateBeforeRun: true,
			MaxRunsPerSession:        10,
			SiteProbeMaxBytes:        65536,
			SiteProbeTimeoutSeconds:  25,
			AutoSaveTemplates:        true,
		},
	}
	b, err := os.ReadFile(configPath)
	if err != nil {
		return Config{}, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", configPath, err)
	}
	if llm, _ := doc["llm"].(map[string]any); llm != nil {
		if v, ok := llm["model"].(string); ok {
			cfg.LLM.Model = v
		}
		if v, ok := llm["api_key"].(string); ok {
			cfg.LLM.APIKey = v
		}
		if v, ok := llm["base_url"].(string); ok {
			cfg.LLM.BaseURL = v
		}
	}
	if har, _ := doc["harness"].(map[string]any); har != nil {
		if v, ok := intFrom(har["max_steps"]); ok && v > 0 {
			cfg.Harness.MaxSteps = v
		}
		if v, ok := har["require_validate_before_run"].(bool); ok {
			cfg.Harness.RequireValidateBeforeRun = v
		}
		if v, ok := intFrom(har["max_runs_per_session"]); ok {
			cfg.Harness.MaxRunsPerSession = v
		}
		if v, ok := har["auto_save_templates"].(bool); ok {
			cfg.Harness.AutoSaveTemplates = v
		}
		if v, ok := intFrom(har["site_probe_max_bytes"]); ok && v > 0 {
			cfg.Harness.SiteProbeMaxBytes = v
		}
		switch v := har["site_probe_timeout_seconds"].(type) {
		case int:
			if v > 0 {
				cfg.Harness.SiteProbeTimeoutSeconds = float64(v)
			}
		case float64:
			if v > 0 {
				cfg.Harness.SiteProbeTimeoutSeconds = v
			}
		}
	}
	return cfg, nil
}

func intFrom(v any) (int, bool) {
	switch t := v.(type) {
	case int:
		return t, true
	case int64:
		return int(t), true
	case float64:
		return int(t), true
	default:
		return 0, false
	}
}
