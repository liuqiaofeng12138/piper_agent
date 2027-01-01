package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadLegacyConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.yaml")
	err := os.WriteFile(path, []byte(`
gateway:
  listen: ":9090"
  session:
    driver: memory
  classifier:
    mode: llm
agents:
  - id: general_chat
    enabled: true
    default: true
  - id: web_crawler
    enabled: false
artifacts:
  dir: existing-artifacts
`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != ":9090" || cfg.Session.Driver != "memory" || cfg.ArtifactsDir != "existing-artifacts" {
		t.Fatalf("legacy config not loaded: %+v", cfg)
	}
}
