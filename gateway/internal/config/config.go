package config

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const WebCrawlerID = "web_crawler"

type Config struct {
	Listen              string        `yaml:"listen"`
	ConfigPath          string        `yaml:"-"`
	Auth                Auth          `yaml:"auth"`
	Session             SessionConfig `yaml:"session"`
	ChatTimeoutSeconds  int           `yaml:"chat_timeout_seconds"`
	MaxRequestBodyBytes int64         `yaml:"max_request_body_bytes"`
	RateLimitPerMinute  int           `yaml:"rate_limit_per_minute"`
	ArtifactsDir        string        `yaml:"-"`
}

type AuthUser struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type Auth struct {
	Mode          string     `yaml:"mode"` // none | bearer | login
	Token         string     `yaml:"token"`
	JWTSecret     string     `yaml:"jwt_secret"`
	TokenTTLHours int        `yaml:"token_ttl_hours"`
	Users         []AuthUser `yaml:"users"`
}

type SessionConfig struct {
	Driver     string `yaml:"driver"`
	SQLitePath string `yaml:"sqlite_path"`
}

func DefaultConfigPath() string {
	return filepath.Join("..", "deploy", "config", "local.yaml")
}

func Load(path string) (*Config, error) {
	cfg := &Config{
		Listen: ":8080",
		Auth: Auth{
			Mode:          "login",
			JWTSecret:     "piper-dev-jwt-secret",
			TokenTTLHours: 72,
			Users: []AuthUser{
				{Username: "admin", Password: "password"},
			},
		},
		Session:             SessionConfig{Driver: "sqlite", SQLitePath: "../../data/gateway.db"},
		ChatTimeoutSeconds:  600,
		MaxRequestBodyBytes: 1 << 20,
		RateLimitPerMinute:  60,
		ArtifactsDir:        "../../data/artifacts",
	}
	if path == "" {
		return cfg, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg.ConfigPath = filepath.Clean(path)

	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	gw, _ := doc["gateway"].(map[string]any)
	if gw != nil {
		if v, ok := gw["listen"].(string); ok && v != "" {
			cfg.Listen = v
		}
		if v, ok := intFromYAML(gw["chat_timeout_seconds"]); ok && v > 0 {
			cfg.ChatTimeoutSeconds = v
		}
		if v, ok := intFromYAML(gw["max_request_body_bytes"]); ok && v > 0 {
			cfg.MaxRequestBodyBytes = int64(v)
		}
		if v, ok := intFromYAML(gw["rate_limit_per_minute"]); ok && v > 0 {
			cfg.RateLimitPerMinute = v
		}
		auth, _ := gw["auth"].(map[string]any)
		if auth != nil {
			if v, ok := auth["mode"].(string); ok && v != "" {
				cfg.Auth.Mode = v
			}
			if v, ok := auth["token"].(string); ok {
				cfg.Auth.Token = v
			}
			if v, ok := auth["jwt_secret"].(string); ok {
				cfg.Auth.JWTSecret = v
			}
			if v, ok := intFromYAML(auth["token_ttl_hours"]); ok && v > 0 {
				cfg.Auth.TokenTTLHours = v
			}
			if users, ok := auth["users"].([]any); ok {
				cfg.Auth.Users = nil
				for _, item := range users {
					m, _ := item.(map[string]any)
					if m == nil {
						continue
					}
					u := AuthUser{}
					if v, ok := m["username"].(string); ok {
						u.Username = v
					}
					if v, ok := m["password"].(string); ok {
						u.Password = v
					}
					if u.Username != "" {
						cfg.Auth.Users = append(cfg.Auth.Users, u)
					}
				}
			}
		}
		sess, _ := gw["session"].(map[string]any)
		if sess != nil {
			if v, ok := sess["driver"].(string); ok && v != "" {
				cfg.Session.Driver = v
			}
			if v, ok := sess["sqlite_path"].(string); ok && v != "" {
				cfg.Session.SQLitePath = v
			}
		}
	}
	if art, _ := doc["artifacts"].(map[string]any); art != nil {
		if v, ok := art["dir"].(string); ok && v != "" {
			cfg.ArtifactsDir = v
		}
	}
	return cfg, nil
}

func intFromYAML(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}
