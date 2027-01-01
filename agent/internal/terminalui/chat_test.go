package terminalui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func testModel(t *testing.T, turn TurnFunc) *model {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.Cleanup(cancel)
	m := newModel(ctx, lipgloss.NewRenderer(io.Discard), turn, Options{ModelName: "test-model", LogPath: "test.log"})
	m.Init()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	return m
}

func TestChatTurnShowsProgressAndResult(t *testing.T) {
	m := testModel(t, func(_ context.Context, prompt string, progress io.Writer) (string, error) {
		if prompt != "查找地震资料" {
			return "", fmt.Errorf("unexpected prompt: %q", prompt)
		}
		fmt.Fprintln(progress, "[MCP] site_probe")
		return "已找到地震资料\x1b[2J", nil
	})
	m.editor.SetValue("查找地震资料")
	_, next := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.isBusy || !strings.Contains(m.View(), "正在等待模型") {
		t.Fatal("expected waiting state")
	}
	_, next = m.Update(next())
	if !strings.Contains(m.View(), "MCP  site_probe") {
		t.Fatal("expected live MCP progress")
	}
	m.Update(next())
	view := m.View()
	if m.isBusy || !strings.Contains(view, "已找到地震资料") || strings.Contains(view, "\x1b[2J") {
		t.Fatalf("unexpected turn completion: %q", view)
	}
}

func TestChatCancellationDoesNotSubmitDraft(t *testing.T) {
	m := testModel(t, func(ctx context.Context, _ string, progress io.Writer) (string, error) {
		fmt.Fprintln(progress, "[MCP] runner_wait_for_complete")
		<-ctx.Done()
		return "", ctx.Err()
	})
	m.editor.SetValue("开始运行")
	_, next := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	_, next = m.Update(next())
	m.editor.SetValue("保留这段草稿")
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
		t.Fatal("must not start overlapping turns")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if !m.isBusy || !m.stopping {
		t.Fatal("should remain busy until cancellation completes")
	}
	end := next().(turnEvent)
	if !errors.Is(end.err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", end.err)
	}
	m.Update(end)
	if m.isBusy || m.editor.Value() != "保留这段草稿" {
		t.Fatal("expected cleared busy state and preserved draft")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.editor.Value() != "开始运行" {
		t.Fatal("history did not restore the submitted prompt")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.editor.Value() != "保留这段草稿" {
		t.Fatal("history did not restore the draft")
	}
}

func TestComposerStartsWithOnePromptAndOnlyGrowsWhenNeeded(t *testing.T) {
	m := testModel(t, nil)
	check := func(wantHeight int) {
		t.Helper()
		if got := strings.Count(m.editorView(), "\n") + 1; got != wantHeight {
			t.Fatalf("composer height=%d, want %d", got, wantHeight)
		}
		if got := strings.Count(ansi.Strip(m.editorView()), "› "); got != 1 {
			t.Fatalf("composer has %d prompt markers, want one", got)
		}
		if got := strings.Count(m.View(), "\n") + 1; got != m.height {
			t.Fatalf("screen rendered %d rows, want %d", got, m.height)
		}
	}
	check(1)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("采集地震数据")})
	check(1)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlJ})
	check(2)
	if !strings.Contains(m.editorView(), "采集地震数据") {
		t.Fatal("growing the editor hid the first input line")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	check(1)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(strings.Repeat("地震", 25))})
	check(2)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	check(1)
}

func TestLayoutKeepsComposerAndStatusInTerminal(t *testing.T) {
	m := testModel(t, nil)
	m.add("Piper", strings.Repeat("中文回复及 https://example.com/some/long/path ", 20))
	for _, dims := range []tea.WindowSizeMsg{{Width: 80, Height: 20}, {Width: 28, Height: 10}, {Width: 18, Height: 8}} {
		m.Update(dims)
		view := m.View()
		if !strings.Contains(view, "就绪") || !strings.Contains(view, "›") {
			t.Fatalf("composer or status is missing for %v", dims)
		}
		rows := strings.Split(view, "\n")
		if len(rows) != dims.Height {
			t.Fatalf("rendered %d lines for %v", len(rows), dims)
		}
		for _, line := range rows {
			if width := ansi.StringWidth(line); width > dims.Width {
				t.Fatalf("rendered width %d for %v: %q", width, dims, line)
			}
		}
	}
}
