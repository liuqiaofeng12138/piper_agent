package crawlermcp

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"piper_agent/internal/config"
	"piper_agent/internal/runtime"
	runtimeclient "piper_agent/internal/runtime/client"
)

//go:embed tool_schemas.json
var toolSchemasRaw []byte

type toolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"inputSchema"`
}

// NewMCPServer serves one crawler session. Example tools and discovery do not start Runtime.
func NewMCPServer(cfg config.Agent) (*mcp.Server, error) {
	var definitions []toolDefinition
	if err := json.Unmarshal(toolSchemasRaw, &definitions); err != nil {
		return nil, fmt.Errorf("decode crawler tool definitions: %w", err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "piper-crawler", Version: "1.0.0"}, nil)
	session := NewSession(uuid.NewString())
	gate := make(chan struct{}, 1)
	var runtimeMu sync.Mutex
	var runtimeClient *runtimeclient.Client
	client := func() (*runtimeclient.Client, error) {
		runtimeMu.Lock()
		defer runtimeMu.Unlock()
		if runtimeClient == nil {
			services, err := runtime.Start(cfg.ConfigPath)
			if err != nil {
				return nil, fmt.Errorf("start crawler runtime: %w", err)
			}
			runtimeClient = runtimeclient.New(services)
		}
		return runtimeClient, nil
	}
	for _, def := range definitions {
		mcp.AddTool(server, &mcp.Tool{Name: def.Name, Description: def.Description, InputSchema: def.Schema},
			func(ctx context.Context, _ *mcp.CallToolRequest, args map[string]any) (*mcp.CallToolResult, any, error) {
				// Cancel by explicit run ID without waiting for a long-running wait tool.
				if def.Name == "runner_cancel" {
					rt, err := client()
					if err != nil {
						return nil, nil, err
					}
					if err := rt.CancelRun(ctx, str(args, "run_id")); err != nil {
						return nil, nil, err
					}
					return toolResult(`{"ok":true,"cancellation_requested":true}`), nil, nil
				}
				select {
				case gate <- struct{}{}:
					defer func() { <-gate }()
				case <-ctx.Done():
					return nil, nil, ctx.Err()
				}
				var rt *runtimeclient.Client
				switch def.Name {
				case "template_author_validate", "template_author_save", "list_proxies", "list_templates", "get_template",
					"runner_execute", "runner_wait_for_complete", "runner_get_data":
					var err error
					rt, err = client()
					if err != nil {
						return nil, nil, err
					}
				}
				h := NewToolHandlers(rt, session, cfg)
				return toolResult(h.Dispatch(ctx, def.Name, args)), nil, nil
			})
	}
	return server, nil
}

func toolResult(text string) *mcp.CallToolResult {
	var body struct {
		Error   string `json:"error"`
		OK      *bool  `json:"ok"`
		Persist struct {
			SaveError string `json:"save_error"`
		} `json:"persist"`
	}
	_ = json.Unmarshal([]byte(text), &body)
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
		IsError: body.Error != "" || body.OK != nil && !*body.OK || body.Persist.SaveError != "",
	}
}
