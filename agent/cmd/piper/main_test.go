package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type bufferCloser struct{ bytes.Buffer }

func (*bufferCloser) Close() error { return nil }

func TestChatCallsDiscoveredMCPTool(t *testing.T) {
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Tools []struct {
				Function struct{ Name string }
			}
			Messages []struct {
				Role    string
				Content string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch calls.Add(1) {
		case 1:
			found := false
			for _, tool := range req.Tools {
				found = found || tool.Function.Name == "load_shared_example_template"
			}
			if !found {
				t.Error("model request did not include discovered MCP tool")
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"call1","type":"function","function":{"name":"load_shared_example_template","arguments":"{\"example_id\":\"http_jsonpath\"}"}}]}}]}`)
		case 2:
			last := req.Messages[len(req.Messages)-1]
			if last.Role != "tool" || !strings.Contains(last.Content, "template_json") {
				t.Errorf("model did not receive MCP output: %+v", last)
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"找到 HTTP 模版。"}}]}`)
		default:
			t.Error("unexpected model call")
			w.WriteHeader(500)
		}
	}))
	defer model.Close()

	path := filepath.Join(t.TempDir(), "local.yaml")
	yaml := "mock: true\nllm:\n  api_key: fake-for-test\n  base_url: " + model.URL + "\n"
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var out bufferCloser
	var progress bytes.Buffer
	if err := run(ctx, []string{"chat", "-f", path, "找一个 HTTP 模版"}, io.NopCloser(strings.NewReader("")), &out, &progress); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || strings.TrimSpace(out.String()) != "找到 HTTP 模版。" ||
		!strings.Contains(progress.String(), "[MCP] load_shared_example_template") {
		t.Fatalf("calls=%d stdout=%q stderr=%q", calls.Load(), out.String(), progress.String())
	}
}
