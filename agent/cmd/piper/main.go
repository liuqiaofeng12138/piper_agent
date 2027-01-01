package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zeromicro/go-zero/core/logx"
	"golang.org/x/term"

	"piper_agent/agent/internal/crawlerharness"
	"piper_agent/agent/internal/terminalui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Reserve the original stdout for CLI replies or MCP frames. Runtime and engine
	// still have some direct stdout logging; send it to stderr for both commands.
	out := os.Stdout
	os.Stdout = os.Stderr
	if err := run(ctx, os.Args[1:], os.Stdin, out, os.Stderr); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, in io.ReadCloser, out io.WriteCloser, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(out, "Usage: piper chat [-f config] [--plain] [prompt]\n       piper mcp [-f config]")
		return nil
	}
	mode := args[0]
	if mode != "chat" && mode != "mcp" {
		return fmt.Errorf("unknown command %q; run piper --help", mode)
	}
	flags := flag.NewFlagSet("piper "+mode, flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("f", os.Getenv("PIPER_CONFIG"), "path to unified config YAML")
	var plain bool
	if mode == "chat" {
		flags.BoolVar(&plain, "plain", false, "use the line-based prompt instead of the full-screen interface")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if mode == "mcp" && flags.NArg() != 0 {
		return fmt.Errorf("piper mcp does not accept a prompt")
	}
	path, err := locateConfig(*configPath)
	if err != nil {
		return err
	}
	cfg, err := crawlerharness.LoadConfig(path)
	if err != nil {
		return err
	}
	server, err := crawlerharness.NewMCPServer(cfg)
	if err != nil {
		return err
	}
	if mode == "mcp" {
		return server.Run(ctx, &mcp.IOTransport{Reader: in, Writer: out})
	}
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		return err
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "piper-cli", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		return err
	}
	defer session.Close()
	loop, err := crawlerharness.NewLoop(ctx, cfg, session)
	if err != nil {
		return err
	}
	turn := func(text string) error {
		reply, err := loop.Turn(ctx, text, stderr)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, reply)
		return err
	}
	if prompt := strings.TrimSpace(strings.Join(flags.Args(), " ")); prompt != "" {
		return turn(prompt)
	}
	if !plain && isTerminal(in) && isTerminal(out) {
		return fullScreenChat(ctx, in, out, loop)
	}
	fmt.Fprintln(stderr, "Piper 网页采集。输入 /exit 退出。")
	stopRead := context.AfterFunc(ctx, func() { _ = in.Close() })
	defer stopRead()
	scan := bufio.NewScanner(in)
	scan.Buffer(make([]byte, 4096), 1<<20)
	for ctx.Err() == nil {
		fmt.Fprint(stderr, "piper> ")
		if !scan.Scan() {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return scan.Err()
		}
		text := strings.TrimSpace(scan.Text())
		switch text {
		case "/exit", "/quit":
			return nil
		case "":
			continue
		}
		if err := turn(text); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			fmt.Fprintln(stderr, err)
		}
	}
	return ctx.Err()
}

func isTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func fullScreenChat(ctx context.Context, in io.Reader, out io.Writer, loop *crawlerharness.Loop) error {
	f, err := os.CreateTemp("", "piper-chat-*.log")
	if err != nil {
		return fmt.Errorf("open terminal session log: %w (use piper chat --plain for console logs)", err)
	}
	defer f.Close()
	previousLog := log.Writer()
	log.SetOutput(f)
	defer log.SetOutput(previousLog)
	previousEngineLog := logx.Reset()
	logx.SetWriter(logx.NewWriter(f))
	defer func() {
		logx.Reset()
		if previousEngineLog != nil {
			logx.SetWriter(previousEngineLog)
		}
	}()
	return terminalui.Run(ctx, in, out, loop.Turn, terminalui.Options{ModelName: loop.Model(), LogPath: f.Name()})
}

func locateConfig(path string) (string, error) {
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
