package crawlermcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"piper_agent/internal/config"
)

func TestCrawlerMCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "local.yaml")
	if err := os.WriteFile(path, []byte("mock: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadAgent(path)
	if err != nil {
		t.Fatal(err)
	}
	server, err := NewMCPServer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	s, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.ListTools(ctx, nil)
	if err != nil || len(list.Tools) != 14 {
		t.Fatalf("list tools = %v, %v", list, err)
	}
	call := func(name string, args map[string]any, wantError bool) string {
		t.Helper()
		result, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("call %s: %v", name, err)
		}
		if result.IsError != wantError || len(result.Content) != 1 {
			t.Fatalf("call %s error = %v, content = %+v", name, result.IsError, result.Content)
		}
		return result.Content[0].(*mcp.TextContent).Text
	}
	call("load_shared_example_template", map[string]any{"filename": "../../../config.yaml"}, true)
	if _, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "site_probe", Arguments: map[string]any{}}); err == nil {
		t.Fatal("MCP accepted site_probe without the required URL")
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"Piper"}`))
	}))
	defer web.Close()
	probe := call("site_probe", map[string]any{"url": web.URL}, false)
	if !strings.Contains(probe, "Piper") {
		t.Fatalf("missing response preview: %s", probe)
	}
	example := call("load_shared_example_template", map[string]any{"example_id": "http_jsonpath"}, false)
	var tpl map[string]any
	if err := json.Unmarshal([]byte(example), &tpl); err != nil {
		t.Fatal(err)
	}
	call("runner_execute", map[string]any{"template_id": "not-validated"}, true)
	call("template_author_save", map[string]any{"template_json": tpl["template_json"]}, false)
	var run struct {
		ID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(call("runner_execute", map[string]any{}, false)), &run); err != nil || run.ID == "" {
		t.Fatalf("run = %+v, %v", run, err)
	}
	wait := call("runner_wait_for_complete", map[string]any{}, false)
	if !strings.Contains(wait, "RUN_PHASE_SUCCEEDED") {
		t.Fatalf("wait = %s", wait)
	}
	if err := json.Unmarshal([]byte(call("runner_execute", map[string]any{}, false)), &run); err != nil {
		t.Fatal(err)
	}
	call("runner_cancel", map[string]any{"run_id": run.ID}, false)
	wait = call("runner_wait_for_complete", map[string]any{"run_id": run.ID}, false)
	if !strings.Contains(wait, "RUN_PHASE_CANCELLED") {
		t.Fatalf("cancelled wait = %s", wait)
	}
}
