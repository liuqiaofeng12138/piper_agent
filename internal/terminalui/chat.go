// Package terminalui renders the interactive chat without owning the agent session.
package terminalui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type TurnFunc func(context.Context, string, io.Writer) (string, error)

type Options struct {
	ModelName string
	LogPath   string
}

func Run(ctx context.Context, in io.Reader, out io.Writer, turn TurnFunc, opts Options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newModel(ctx, lipgloss.NewRenderer(out), turn, opts)
	_, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out),
		tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

type entry struct {
	label string
	text  string
}

type turnEvent struct {
	progress string
	reply    string
	err      error
	done     bool
}

type model struct {
	ctx        context.Context
	turn       TurnFunc
	opts       Options
	editor     textarea.Model
	editorRows int
	view       viewport.Model
	entries    []entry
	history    []string
	draft      string
	histPos    int
	width      int
	height     int
	isBusy     bool
	stopping   bool
	cancel     context.CancelFunc
	events     <-chan turnEvent
	lastTool   string
	accent     lipgloss.Style
	muted      lipgloss.Style
	tool       lipgloss.Style
	warn       lipgloss.Style
}

const help = "Enter 发送 · Alt+Enter 或 Ctrl+J 换行 · ↑/↓ 浏览输入历史 · PgUp/PgDn 滚动\nEsc 停止当前对话 · Ctrl+C 清空/退出 · /help 帮助 · /log 日志路径 · /exit 退出"

func newModel(ctx context.Context, renderer *lipgloss.Renderer, turn TurnFunc, opts Options) *model {
	editor := textarea.New()
	editor.Prompt = ""
	editor.Placeholder = "描述要采集的网页和字段…"
	editor.ShowLineNumbers = false
	editor.EndOfBufferCharacter = ' '
	editor.CharLimit = 0 // Match plain chat's input limit at the whole-prompt level.
	editor.MaxHeight = 3
	editor.MaxWidth = 0
	editor.SetHeight(editor.MaxHeight)
	editor.FocusedStyle.CursorLine = lipgloss.NewStyle()
	v := viewport.New(0, 0)
	accent := renderer.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "62", Dark: "141"}).Bold(true)
	return &model{
		ctx: ctx, turn: turn, opts: opts, editor: editor, editorRows: 1, view: v,
		accent:  accent,
		muted:   renderer.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "242", Dark: "246"}),
		tool:    renderer.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "30", Dark: "80"}),
		warn:    renderer.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "124", Dark: "203"}),
		entries: []entry{{"欢迎", "输入采集需求开始，例如「列出内置采集模版」。\n使用 /help 查看快捷键。"}},
	}
}

func (m *model) Init() tea.Cmd { return m.editor.Focus() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		follow := m.view.AtBottom()
		m.width, m.height = msg.Width, msg.Height
		m.editor.SetWidth(max(1, m.contentWidth()-2))
		m.view.Width = m.contentWidth()
		m.resizeEditor(follow)
		m.refresh(follow)
		return m, nil
	case turnEvent:
		if !msg.done {
			m.lastTool = clean(msg.progress)
			m.add("MCP", m.lastTool)
			return m, waitForEvent(m.ctx, m.events)
		}
		m.isBusy, m.stopping, m.cancel, m.lastTool = false, false, nil, ""
		switch {
		case errors.Is(msg.err, context.Canceled):
			m.add("提示", "已停止当前对话。已提交的采集任务可能仍会运行。")
		case msg.err != nil:
			m.add("错误", msg.err.Error())
		case strings.TrimSpace(msg.reply) == "":
			m.add("Piper", "模型没有返回文本。")
		default:
			m.add("Piper", msg.reply)
		}
		return m, nil
	case tea.MouseMsg:
		var cmd tea.Cmd
		m.view, cmd = m.view.Update(msg)
		return m, cmd
	case tea.KeyMsg:
		defer func() { m.resizeEditor(m.view.AtBottom()) }()
		switch msg.String() {
		case "esc":
			m.stopTurn()
			return m, nil
		case "ctrl+c":
			if m.isBusy {
				m.stopTurn()
				return m, nil
			}
			if m.editor.Value() != "" {
				m.editor.Reset()
				m.histPos = len(m.history)
				return m, nil
			}
			return m, tea.Quit
		case "ctrl+d":
			if !m.isBusy && m.editor.Value() == "" {
				return m, tea.Quit
			}
		case "pgup", "pgdown", "ctrl+home", "ctrl+end":
			switch msg.String() {
			case "ctrl+home":
				m.view.GotoTop()
			case "ctrl+end":
				m.view.GotoBottom()
			default:
				m.view, _ = m.view.Update(msg)
			}
			return m, nil
		case "up", "down":
			if !strings.Contains(m.editor.Value(), "\n") || m.histPos < len(m.history) {
				m.walkHistory(msg.String() == "up")
				return m, nil
			}
		case "enter":
			return m, m.submit()
		case "alt+enter", "ctrl+j":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		}
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return m, cmd
	default:
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return m, cmd
	}
}

func (m *model) submit() tea.Cmd {
	prompt := strings.TrimSpace(m.editor.Value())
	switch prompt {
	case "":
		return nil
	case "/exit", "/quit":
		m.stopTurn()
		return tea.Quit
	case "/help":
		m.editor.Reset()
		m.add("帮助", help)
		return nil
	case "/log":
		m.editor.Reset()
		m.add("运行日志", m.opts.LogPath)
		return nil
	}
	if m.isBusy {
		return nil // Keep the draft until the current turn has finished.
	}
	if len(prompt) > 1<<20 {
		m.add("错误", "输入超过 1 MiB，请缩短后重试。")
		return nil
	}
	m.editor.Reset()
	m.history = append(m.history, prompt)
	m.histPos, m.draft = len(m.history), ""
	m.entries = append(m.entries, entry{"你", clean(prompt)})
	m.refresh(true)
	m.isBusy = true
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	events := make(chan turnEvent, 1)
	m.events = events
	root := m.ctx
	turn := m.turn
	return func() tea.Msg {
		go func() {
			defer cancel()
			reply, err := turn(ctx, prompt, eventWriter{ctx, events})
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			select {
			case events <- turnEvent{reply: reply, err: err, done: true}:
			case <-root.Done():
			}
		}()
		return waitForEvent(root, events)()
	}
}

func (m *model) stopTurn() {
	if m.isBusy && m.cancel != nil {
		m.stopping = true
		m.cancel()
	}
}

func waitForEvent(ctx context.Context, events <-chan turnEvent) tea.Cmd {
	return func() tea.Msg {
		select {
		case ev := <-events:
			return ev
		case <-ctx.Done():
			return nil
		}
	}
}

type eventWriter struct {
	ctx    context.Context
	events chan<- turnEvent
}

func (w eventWriter) Write(p []byte) (int, error) {
	line := strings.TrimSpace(strings.TrimPrefix(string(p), "[MCP]"))
	select {
	case w.events <- turnEvent{progress: line}:
		return len(p), nil
	case <-w.ctx.Done():
		return 0, w.ctx.Err()
	}
}

func (m *model) walkHistory(older bool) {
	if len(m.history) == 0 || !older && m.histPos == len(m.history) {
		return
	}
	if m.histPos == len(m.history) {
		m.draft = m.editor.Value()
	}
	if older {
		m.histPos = max(0, m.histPos-1)
	} else {
		m.histPos = min(len(m.history), m.histPos+1)
	}
	value := m.draft
	if m.histPos < len(m.history) {
		value = m.history[m.histPos]
	}
	m.editor.SetValue(value)
}

func (m *model) add(label, text string) {
	m.entries = append(m.entries, entry{label, clean(text)})
	m.refresh(false)
}

func (m *model) refresh(forceBottom bool) {
	follow := forceBottom || m.view.AtBottom()
	var body strings.Builder
	for i, e := range m.entries {
		if i > 0 {
			if e.label == "MCP" {
				body.WriteByte('\n')
			} else {
				body.WriteString("\n\n")
			}
		}
		switch e.label {
		case "MCP":
			body.WriteString(m.tool.Render(ansi.Truncate("  ◆ MCP  "+e.text, m.contentWidth(), "…")))
		default:
			style := m.accent
			if e.label == "错误" {
				style = m.warn
			}
			body.WriteString(style.Render(e.label))
			body.WriteByte('\n')
			body.WriteString(ansi.Wrap(e.text, m.contentWidth(), ""))
		}
	}
	m.view.SetContent(body.String())
	if follow {
		m.view.GotoBottom()
	}
}

func (m *model) contentWidth() int { return max(1, m.width-2) }

func (m *model) resizeEditor(follow bool) {
	limit := min(m.editor.MaxHeight, max(1, m.height-7))
	rows := m.editor.LineCount()
	if rows < limit && m.editor.Width() > 0 {
		softWrapped := ansi.Wrap(m.editor.Value(), m.editor.Width(), "")
		rows = max(rows, strings.Count(softWrapped, "\n")+1, m.editor.LineInfo().Height)
	}
	h := min(limit, max(1, rows))
	// Keep the underlying textarea tall enough for the next edit, so it
	// doesn't scroll away the first line before the composer has grown.
	if m.editor.Height() != limit {
		m.editor.SetHeight(limit)
	}
	m.editorRows = h
	m.view.Height = max(0, m.height-h-5)
	if follow {
		m.view.GotoBottom()
	} else {
		m.view.SetYOffset(m.view.YOffset)
	}
}

func (m *model) editorView() string {
	rows := strings.Split(m.editor.View(), "\n")
	rows = rows[:min(m.editorRows, len(rows))]
	for i := range rows {
		if i == 0 {
			rows[i] = m.accent.Render("› ") + rows[i]
		} else {
			rows[i] = "  " + rows[i]
		}
	}
	return strings.Join(rows, "\n")
}

func (m *model) View() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	if m.width < 18 || m.height < 8 {
		return ansi.Truncate("请放大终端 · /exit 退出", m.width, "…")
	}
	width := m.contentWidth()
	crop := func(s string) string { return ansi.Truncate(s, width, "…") }
	status := "就绪"
	switch {
	case m.stopping:
		status = "正在停止当前对话…"
	case m.isBusy && m.lastTool != "":
		status = "正在执行 · MCP " + m.lastTool
	case m.isBusy:
		status = "正在等待模型…"
	}
	rule := m.muted.Render(strings.Repeat("─", width))
	footer := fmt.Sprintf("%s · %s", status, strings.ReplaceAll(clean(m.opts.ModelName), "\n", " "))
	if !m.view.AtBottom() {
		footer += " · PgDn 向下"
	}
	return strings.Join([]string{
		crop(m.accent.Render("◆ Piper") + m.muted.Render("  网页采集 Agent")),
		m.muted.Render(crop("Enter 发送 · Esc 停止 · PgUp/PgDn 滚动 · /help")),
		m.view.View(),
		rule,
		m.editorView(),
		rule,
		m.muted.Render(crop(footer)),
	}, "\n")
}

// Model/tool output is untrusted terminal text, not an ANSI control channel.
func clean(s string) string {
	s = strings.ReplaceAll(ansi.Strip(s), "\r\n", "\n")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r == '\n':
			return r
		case unicode.IsControl(r):
			return -1
		default:
			return r
		}
	}, s)
}
