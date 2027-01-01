package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"piper_agent/gateway/internal/config"
	"piper_agent/gateway/internal/run"
	"piper_agent/gateway/internal/session"
	agentv1 "piper_agent/gateway/pkg/pb/agent/v1"
)

type testCrawler struct {
	last *agentv1.ExecuteRequest
}

func (*testCrawler) Health(context.Context) error            { return nil }
func (*testCrawler) CancelRun(context.Context, string) error { return nil }
func (*testCrawler) Close()                                  {}
func (c *testCrawler) Execute(_ context.Context, req *agentv1.ExecuteRequest, send func(*agentv1.ExecuteEvent) error) error {
	c.last = req
	return send(&agentv1.ExecuteEvent{Type: "message.done", Content: "采集结果"})
}

func TestCrawlerOnlyAPI(t *testing.T) {
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	store := session.NewMemoryStore()
	legacy := store.CreateConversation("", "历史会话")
	store.SetPreferredAgent(legacy.ID, "doc_rag")
	worker := &testCrawler{}
	handler := NewHandler(&Deps{Store: store, Config: cfg, Worker: worker, Runs: run.NewRegistry()})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/agents", nil))
	var agents struct{ Agents []agentInfo }
	if err := json.Unmarshal(rec.Body.Bytes(), &agents); err != nil || len(agents.Agents) != 1 ||
		agents.Agents[0].ID != config.WebCrawlerID || !agents.Agents[0].Healthy {
		t.Fatalf("agents status=%d body=%s err=%v", rec.Code, rec.Body.String(), err)
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/completions",
		strings.NewReader(`{"conversation_id":"`+legacy.ID+`","message":"列出采集模版"}`))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"type":"stream.end"`) ||
		worker.last.GetAgentId() != config.WebCrawlerID || worker.last.GetConversationId() != legacy.ID {
		t.Fatalf("crawler chat status=%d body=%s request=%v", rec.Code, rec.Body.String(), worker.last)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/chat/completions", strings.NewReader(""))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=example")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("upload status=%d body=%s", rec.Code, rec.Body.String())
	}
}
