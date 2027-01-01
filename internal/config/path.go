package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// ResolvePath finds an explicit YAML file or the local configuration of the enclosing checkout.
func ResolvePath(path string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	exe, _ := os.Executable()
	if path != "" {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		if info, err := os.Stat(abs); err != nil || info.IsDir() {
			return "", fmt.Errorf("configuration file not found: %s", abs)
		}
		return abs, nil
	}
	root := repoRoot(cwd, filepath.Dir(exe))
	if root == "" {
		return "", fmt.Errorf("provide -f or PIPER_CONFIG to locate the configuration")
	}
	path = filepath.Join(root, "deploy", "config", "local.yaml")
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("create %s from local.yaml.example, or pass -f", path)
	}
	return path, nil
}

func repoRoot(starts ...string) string {
	for _, start := range starts {
		for dir := start; dir != ""; dir = filepath.Dir(dir) {
			if _, err := os.Stat(filepath.Join(dir, "deploy", "config", "local.yaml.example")); err == nil {
				return dir
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	return ""
}
