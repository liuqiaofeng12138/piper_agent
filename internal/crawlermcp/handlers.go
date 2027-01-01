package crawlermcp

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"piper_agent/internal/config"
	runtimeclient "piper_agent/internal/runtime/client"
	commonv1 "piper_agent/internal/runtime/pb/common/v1"
)

//go:embed examples/*.json
var examples embed.FS

type ToolHandlers struct {
	client  *runtimeclient.Client
	session *Session
	cfg     config.Agent
}

func NewToolHandlers(client *runtimeclient.Client, session *Session, cfg config.Agent) *ToolHandlers {
	return &ToolHandlers{client: client, session: session, cfg: cfg}
}

func (h *ToolHandlers) Dispatch(ctx context.Context, name string, args map[string]any) string {
	switch name {
	case "site_probe":
		return h.siteProbe(ctx, args)
	case "search_similar_templates":
		return h.searchSimilarTemplates(args)
	case "load_shared_example_template":
		return h.loadSharedExample(args)
	case "list_templates":
		page, _ := intFrom(args["page"])
		size, _ := intFrom(args["size"])
		resp, err := h.client.ListTemplates(ctx, str(args, "query"), int32(page), int32(size))
		if err != nil {
			return jsonErr(err.Error())
		}
		items := make([]map[string]string, 0, len(resp.GetTemplates()))
		for _, t := range resp.GetTemplates() {
			items = append(items, map[string]string{"template_id": t.GetId(), "name": t.GetName(), "domain": t.GetDomain()})
		}
		b, _ := json.Marshal(map[string]any{"templates": items, "total": resp.GetTotal()})
		return string(b)
	case "get_template":
		resp, err := h.client.GetTemplate(ctx, str(args, "template_id"))
		if err != nil {
			return jsonErr(err.Error())
		}
		t := resp.GetTemplate()
		b, _ := json.Marshal(map[string]string{"template_id": t.GetId(), "template_json": string(t.GetJsonPayload())})
		return string(b)
	case "template_author_validate":
		return h.templateValidate(ctx, args, false)
	case "template_author_save":
		return h.templateValidate(ctx, args, true)
	case "param_filler_suggest":
		return h.paramFillerSuggest(args)
	case "list_proxies":
		return h.listProxies(ctx, args)
	case "select_proxy":
		return h.selectProxy(args)
	case "runner_execute":
		return h.runnerExecute(ctx, args)
	case "runner_wait_for_complete":
		return h.runnerWait(ctx, args)
	case "runner_get_data":
		return h.runnerGetData(ctx, args)
	default:
		return jsonErr("unknown tool " + name)
	}
}

func jsonErr(msg string) string {
	b, _ := json.Marshal(map[string]string{"error": msg})
	return string(b)
}

func str(args map[string]any, key string) string {
	s, _ := args[key].(string)
	return strings.TrimSpace(s)
}

func intFrom(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	default:
		return 0, false
	}
}

func (h *ToolHandlers) siteProbe(ctx context.Context, args map[string]any) string {
	url := str(args, "url")
	if url == "" {
		return jsonErr("url required")
	}
	timeout := h.cfg.Harness.SiteProbeTimeoutSeconds
	if v, ok := args["timeout_seconds"].(float64); ok && v > 0 {
		timeout = v
	}
	maxBytes := h.cfg.Harness.SiteProbeMaxBytes
	if v, ok := args["max_body_bytes"].(float64); ok && v > 0 {
		maxBytes = int(v)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout*float64(time.Second)))
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return jsonErr(err.Error())
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return jsonErr(err.Error())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxBytes)))
	if err != nil {
		return jsonErr(err.Error())
	}
	out := map[string]any{
		"ok":           true,
		"url":          url,
		"final_url":    resp.Request.URL.String(),
		"status_code":  resp.StatusCode,
		"content_type": resp.Header.Get("Content-Type"),
		"body_preview": string(body[:min(len(body), 2000)]),
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (h *ToolHandlers) searchSimilarTemplates(args map[string]any) string {
	query := strings.ToLower(str(args, "query"))
	topK := 5
	if v, ok := intFrom(args["top_k"]); ok && v > 0 {
		topK = v
	}
	type hit struct {
		TemplateID string  `json:"template_id"`
		Name       string  `json:"name"`
		Score      float64 `json:"score"`
		Source     string  `json:"source"`
		Snippet    string  `json:"snippet"`
	}
	hits := []hit{}
	entries, _ := fs.Glob(examples, "examples/*.json")
	for _, file := range entries {
		b, err := examples.ReadFile(file)
		if err != nil {
			continue
		}
		name := path.Base(file)
		text := strings.ToLower(name + " " + string(b))
		score := 0.0
		for _, word := range strings.Fields(query) {
			if len(word) > 2 && strings.Contains(text, word) {
				score += 1
			}
		}
		if score == 0 && query != "" {
			continue
		}
		var doc map[string]any
		_ = json.Unmarshal(b, &doc)
		tid := str(doc, "id")
		if tid == "" {
			tid = strings.TrimSuffix(name, ".json")
		}
		hits = append(hits, hit{
			TemplateID: tid,
			Name:       str(doc, "name"),
			Score:      score,
			Source:     "bundled examples",
			Snippet:    name,
		})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > topK {
		hits = hits[:topK]
	}
	b, _ := json.Marshal(hits)
	return string(b)
}

func (h *ToolHandlers) loadSharedExample(args map[string]any) string {
	key := str(args, "example_id")
	if key == "" {
		key = str(args, "filename")
	}
	if key == "" {
		return jsonErr("example_id or filename required")
	}
	if strings.ContainsAny(key, `/\:`) || key == "." || key == ".." {
		return jsonErr("expected a shared example name, not a path")
	}
	candidates := []string{"examples/" + key, "examples/" + key + ".json"}
	var b []byte
	var filename string
	for _, p := range candidates {
		data, err := examples.ReadFile(p)
		if err == nil {
			b = data
			filename = path.Base(p)
			break
		}
	}
	if b == nil {
		return jsonErr("shared example not found: " + key)
	}
	var doc map[string]any
	if json.Unmarshal(b, &doc) != nil {
		return jsonErr("invalid json")
	}
	tid := str(doc, "id")
	if tid == "" {
		tid = strings.TrimSuffix(filename, ".json")
	}
	out := map[string]any{
		"template_id":   tid,
		"source":        "bundled examples/" + filename,
		"template_json": string(b),
	}
	resp, _ := json.Marshal(out)
	return string(resp)
}

func (h *ToolHandlers) templateValidate(ctx context.Context, args map[string]any, save bool) string {
	vars := map[string]string{}
	if raw, ok := args["vars"].(map[string]any); ok {
		for k, v := range raw {
			vars[k] = fmt.Sprint(v)
		}
	}
	tid := str(args, "template_id")
	if raw := str(args, "template_json"); raw != "" {
		var doc map[string]any
		if err := json.Unmarshal([]byte(raw), &doc); err != nil || doc == nil {
			return jsonErr("template_json must contain a JSON object")
		}
		if tid == "" {
			tid = str(doc, "id")
		}
		if tid == "" {
			tid = str(doc, "name")
		}
		if tid == "" {
			return jsonErr("template_id, id or name required")
		}
		doc["id"] = tid
		payload, _ := json.Marshal(doc)
		resp, err := h.client.ValidateTemplate(ctx, tid, str(doc, "name"), str(doc, "domain"), payload, vars, false)
		if err != nil {
			return jsonErr(err.Error())
		}
		if !resp.GetOk() {
			return formatValidateResp(resp, tid)
		}
		persisted := save || h.cfg.Harness.AutoSaveTemplates
		if persisted {
			if err := h.persistTemplate(ctx, doc, tid); err != nil {
				return formatValidateRespWithPersist(resp, tid, err.Error(), false)
			}
		}
		h.session.ValidatedTemplates[tid] = templateEngine(doc)
		h.session.LastTemplateID = tid
		return formatValidateRespWithPersist(resp, tid, "", persisted)
	}
	if save {
		return jsonErr("template_json required")
	}
	if tid != "" {
		resp, err := h.client.ValidateTemplate(ctx, tid, "", "", nil, vars, true)
		if err != nil {
			return jsonErr(err.Error())
		}
		if resp.GetOk() {
			h.session.ValidatedTemplates[tid] = ""
			h.session.LastTemplateID = tid
		}
		return formatValidateResp(resp, tid)
	}
	return jsonErr("template_json or template_id required")
}

func formatValidateResp(resp interface {
	GetOk() bool
	GetDiagnostics() []*commonv1.Diagnostic
}, tid string) string {
	return formatValidateRespWithPersist(resp, tid, "", false)
}

func formatValidateRespWithPersist(resp interface {
	GetOk() bool
	GetDiagnostics() []*commonv1.Diagnostic
}, tid, persistErr string, persisted bool) string {
	diags := make([]map[string]string, 0)
	for _, d := range resp.GetDiagnostics() {
		diags = append(diags, map[string]string{"code": d.GetCode(), "path": d.GetPath(), "message": d.GetMessage()})
	}
	out := map[string]any{"ok": resp.GetOk(), "template_id": tid, "diagnostics": diags}
	if persistErr != "" {
		out["persist"] = map[string]string{"save_error": persistErr}
	} else if persisted {
		out["persist"] = map[string]string{"status": "upserted"}
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func (h *ToolHandlers) persistTemplate(ctx context.Context, doc map[string]any, tid string) error {
	name := str(doc, "name")
	payload, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = h.client.UpsertTemplate(ctx, tid, name, payload)
	return err
}

func normalizeProxyID(pid string) string {
	pid = strings.TrimSpace(pid)
	switch strings.ToLower(pid) {
	case "", "none", "null", "<nil>", "direct", "直连":
		return ""
	}
	return pid
}

func templateEngine(doc map[string]any) string {
	builder, _ := doc["builder"].(map[string]any)
	if strings.EqualFold(str(builder, "type"), "chrome") {
		return "chrome"
	}
	return "http"
}

func (h *ToolHandlers) paramFillerSuggest(args map[string]any) string {
	text := str(args, "user_text")
	vars := map[string]string{}
	if m := regexp.MustCompile(`https?://[^\s"']+`).FindString(text); m != "" {
		vars["url"] = m
	}
	out := map[string]any{"vars": vars}
	b, _ := json.Marshal(out)
	return string(b)
}

func (h *ToolHandlers) listProxies(ctx context.Context, args map[string]any) string {
	size := 20
	if v, ok := intFrom(args["size"]); ok {
		size = v
	}
	resp, err := h.client.ListProxies(ctx, size, str(args, "status"))
	if err != nil {
		return jsonErr(err.Error())
	}
	rows := make([]map[string]string, 0, len(resp.GetProxies()))
	for _, p := range resp.GetProxies() {
		rows = append(rows, map[string]string{"id": p.GetId(), "name": p.GetName(), "domain": p.GetDomain(), "status": p.GetStatus()})
	}
	out := map[string]any{"proxies": rows, "total": resp.GetTotal()}
	b, _ := json.Marshal(out)
	return string(b)
}

func (h *ToolHandlers) selectProxy(args map[string]any) string {
	pid := str(args, "proxy_id")
	if pid == "" {
		return jsonErr("proxy_id required")
	}
	h.session.SelectedProxyID = normalizeProxyID(pid)
	b, _ := json.Marshal(map[string]string{"selected_proxy_id": pid})
	return string(b)
}

func (h *ToolHandlers) runnerExecute(ctx context.Context, args map[string]any) string {
	tid := str(args, "template_id")
	if tid == "" {
		tid = h.session.LastTemplateID
	}
	if tid == "" {
		return jsonErr("template_id required")
	}
	if h.cfg.Harness.RequireValidateBeforeRun {
		if _, ok := h.session.ValidatedTemplates[tid]; !ok {
			return jsonErr("template " + tid + " not validated; call template_author_validate first")
		}
	}
	if h.cfg.Harness.MaxRunsPerSession > 0 && h.session.RunCount >= h.cfg.Harness.MaxRunsPerSession {
		return jsonErr(fmt.Sprintf("session run limit reached (%d)", h.cfg.Harness.MaxRunsPerSession))
	}
	vars := map[string]string{}
	if raw, ok := args["vars"].(map[string]any); ok {
		for k, v := range raw {
			vars[k] = fmt.Sprint(v)
		}
	}
	engine := str(args, "engine")
	if engine == "" || engine == "auto" {
		engine = h.session.ValidatedTemplates[tid]
		if engine == "" {
			var doc map[string]any
			if template, err := h.client.GetTemplate(ctx, tid); err == nil {
				_ = json.Unmarshal(template.GetTemplate().GetJsonPayload(), &doc)
			}
			engine = templateEngine(doc)
		}
	}
	proxyID := normalizeProxyID(str(args, "proxy_id"))
	if str(args, "proxy_id") == "" {
		proxyID = normalizeProxyID(h.session.SelectedProxyID)
	}
	resp, err := h.client.RunTemplate(ctx, tid, h.session.SessionID, engine, proxyID, "", vars)
	if err != nil {
		return jsonErr(err.Error())
	}
	h.session.RunCount++
	h.session.LastRunID = resp.GetRunId()
	if resp.GetStatus() != nil {
		h.session.LastTokenID = resp.GetStatus().GetTokenId()
	}
	out := map[string]any{
		"run_id":   resp.GetRunId(),
		"token_id": resp.GetStatus().GetTokenId(),
		"phase":    int(resp.GetStatus().GetPhase()),
		"engine":   engine,
		"proxy_id": proxyID,
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func (h *ToolHandlers) runnerWait(ctx context.Context, args map[string]any) string {
	runID := str(args, "run_id")
	if runID == "" {
		runID = h.session.LastRunID
	}
	if runID == "" {
		return jsonErr("no run_id")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	events, phase, err := h.client.AwaitRun(ctx, runID)
	if err != nil {
		return jsonErr(err.Error())
	}
	phases := make([]string, 0, len(events))
	var messages []string
	for _, ev := range events {
		phases = append(phases, ev.GetStatus().GetPhase().String())
		if ev.GetMessage() != "" {
			messages = append(messages, ev.GetMessage())
		}
	}
	final := phase.String()
	if len(phases) > 0 {
		final = phases[len(phases)-1]
	}
	if len(messages) > 5 {
		messages = messages[len(messages)-5:]
	}
	out := map[string]any{"run_id": runID, "phases": phases, "messages": messages, "final": final}
	b, _ := json.Marshal(out)
	return string(b)
}

func (h *ToolHandlers) runnerGetData(ctx context.Context, args map[string]any) string {
	tokenID := str(args, "token_id")
	if tokenID == "" {
		tokenID = h.session.LastTokenID
	}
	if tokenID == "" {
		tokenID = h.session.LastRunID
	}
	if tokenID == "" {
		return jsonErr("no token_id")
	}
	resp, err := h.client.GetTokenData(ctx, tokenID)
	if err != nil {
		return jsonErr(err.Error())
	}
	var payload any
	if json.Unmarshal(resp.GetPayloadJson(), &payload) != nil {
		payload = map[string]string{"raw": string(resp.GetPayloadJson())}
	}
	b, _ := json.Marshal(payload)
	return string(b)
}
