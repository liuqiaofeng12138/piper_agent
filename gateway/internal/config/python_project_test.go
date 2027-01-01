package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPythonProjectDirFromModule(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	mustMkdir(t, filepath.Join(repo, "rag_agent"))
	_ = os.WriteFile(filepath.Join(repo, "rag_agent", "pyproject.toml"), []byte("[project]\n"), 0o644)

	a := AgentSpec{ID: "doc_rag", Module: "rag_agent.workers.doc_rag"}
	dir, err := a.PythonProjectDir(repo)
	if err != nil || dir != "rag_agent" {
		t.Fatalf("dir=%q err=%v", dir, err)
	}
}

func TestPythonProjectDirPiperAgent(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	mustMkdir(t, filepath.Join(repo, "general_agent"))
	_ = os.WriteFile(filepath.Join(repo, "general_agent", "pyproject.toml"), []byte("[project]\n"), 0o644)

	a := AgentSpec{ID: "general_chat", Module: "piper_agent.workers.general_chat"}
	dir, err := a.PythonProjectDir(repo)
	if err != nil || dir != "general_agent" {
		t.Fatalf("dir=%q err=%v", dir, err)
	}
}

func TestPythonProjectDirPaperAgent(t *testing.T) {
	a := AgentSpec{ID: "paper_search", Module: "paper_agent.workers.paper_search"}
	for _, tt := range []struct {
		name string
		dirs []string
		want string
	}{
		{"relocated", []string{"web_crawler_agent"}, "web_crawler_agent"},
		{"legacy", []string{"paper_agent"}, "paper_agent"},
		{"both", []string{"paper_agent", "web_crawler_agent"}, "paper_agent"},
		{"missing", nil, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := t.TempDir()
			for _, dir := range tt.dirs {
				mustMkdir(t, filepath.Join(repo, dir))
				if err := os.WriteFile(filepath.Join(repo, dir, "pyproject.toml"), []byte("[project]\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got, err := a.PythonProjectDir(repo)
			if got != tt.want || (err != nil) != (tt.want == "") {
				t.Fatalf("dir=%q err=%v, want dir=%q", got, err, tt.want)
			}
		})
	}
}

func TestPythonProjectDirOverride(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo")
	mustMkdir(t, filepath.Join(repo, "custom_agent"))
	_ = os.WriteFile(filepath.Join(repo, "custom_agent", "pyproject.toml"), []byte("[project]\n"), 0o644)

	a := AgentSpec{
		ID:            "x",
		Module:        "other_pkg.workers.x",
		PythonProject: "custom_agent",
	}
	dir, err := a.PythonProjectDir(repo)
	if err != nil || dir != "custom_agent" {
		t.Fatalf("dir=%q err=%v", dir, err)
	}
}

func mustMkdir(t *testing.T, path string) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}
