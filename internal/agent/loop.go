package agent

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sashabaranov/go-openai"

	"piper_agent/internal/config"
)

//go:embed orchestrator_system.md
var systemPrompt string

type Loop struct {
	client   *openai.Client
	model    string
	maxSteps int
	mcp      *mcp.ClientSession
	tools    []openai.Tool
	history  []openai.ChatCompletionMessage
}

func NewLoop(ctx context.Context, cfg config.Agent, session *mcp.ClientSession) (*Loop, error) {
	if strings.TrimSpace(cfg.LLM.APIKey) == "" {
		return nil, fmt.Errorf("set llm.api_key in %s to use chat", cfg.ConfigPath)
	}
	cliCfg := openai.DefaultConfig(cfg.LLM.APIKey)
	if cfg.LLM.BaseURL != "" {
		cliCfg.BaseURL = cfg.LLM.BaseURL
	}
	model := cfg.LLM.Model
	if model == "" {
		model = "gpt-4o"
	}
	l := &Loop{
		client: openai.NewClientWithConfig(cliCfg), model: model, maxSteps: cfg.Harness.MaxSteps,
		mcp: session, history: []openai.ChatCompletionMessage{{Role: openai.ChatMessageRoleSystem, Content: systemPrompt}},
	}
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, fmt.Errorf("list MCP tools: %w", err)
		}
		l.tools = append(l.tools, openai.Tool{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name: tool.Name, Description: tool.Description, Parameters: tool.InputSchema,
			},
		})
	}
	return l, nil
}

// Model returns the configured model, including its default if omitted.
func (l *Loop) Model() string { return l.model }

// Turn passes model-selected tool calls through MCP and retains only completed turns.
func (l *Loop) Turn(ctx context.Context, text string, progress io.Writer) (string, error) {
	msgs := append(append([]openai.ChatCompletionMessage(nil), l.history...),
		openai.ChatCompletionMessage{Role: openai.ChatMessageRoleUser, Content: text})
	for step := 0; step < l.maxSteps; step++ {
		resp, err := l.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
			Model: l.model, Messages: msgs, Tools: l.tools,
		})
		if err != nil {
			return "", fmt.Errorf("call model: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if len(resp.Choices) == 0 {
			return "", fmt.Errorf("model did not return a response")
		}
		msg := resp.Choices[0].Message
		msgs = append(msgs, msg)
		if len(msg.ToolCalls) == 0 {
			l.history = msgs
			return strings.TrimSpace(msg.Content), nil
		}
		for _, call := range msg.ToolCalls {
			if progress != nil {
				if _, err := fmt.Fprintf(progress, "[MCP] %s\n", call.Function.Name); err != nil && ctx.Err() != nil {
					return "", ctx.Err()
				}
			}
			result, err := l.callTool(ctx, call.Function)
			if err != nil {
				return "", err
			}
			msgs = append(msgs, openai.ChatCompletionMessage{
				Role: openai.ChatMessageRoleTool, ToolCallID: call.ID, Content: result,
			})
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	const limit = "已达到最大工具调用轮数，请缩小任务或继续对话。"
	l.history = append(msgs, openai.ChatCompletionMessage{Role: openai.ChatMessageRoleAssistant, Content: limit})
	return limit, nil
}

func (l *Loop) callTool(ctx context.Context, call openai.FunctionCall) (string, error) {
	args := json.RawMessage(call.Arguments)
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	if !json.Valid(args) {
		return `{"error":"tool arguments must be valid JSON"}`, nil
	}
	result, err := l.mcp.CallTool(ctx, &mcp.CallToolParams{Name: call.Name, Arguments: args})
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		b, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(b), nil
	}
	var parts []string
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, "\n"), nil
}
