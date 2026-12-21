package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const fakeSecret = "not-a-real-secret-0123456789"

func TestMissingCredentials(t *testing.T) {
	var out, errb bytes.Buffer
	code := run(nil, func(k string) string {
		if k == "BLIZZARD_CLIENT_ID" {
			return "some-id"
		}
		return ""
	}, &out, &errb)
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if out.Len() != 0 {
		t.Errorf("stdout must stay empty: %q", out.String())
	}
	if !strings.Contains(errb.String(), "BLIZZARD_CLIENT_SECRET") || strings.Contains(errb.String(), "some-id") {
		t.Errorf("stderr = %q", errb.String())
	}
}

func TestVersionFlag(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"-version"}, func(string) string { return "" }, &out, &errb); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if !strings.HasPrefix(out.String(), "wow-forever-mcp ") {
		t.Errorf("stdout = %q", out.String())
	}
}

func TestUnknownFlag(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"-client-secret=x"}, func(string) string { return "" }, &out, &errb); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
}

// TestStdioBinary builds the real binary and talks MCP to it over stdio,
// which fails if anything but protocol messages reaches stdout. It makes no
// Blizzard calls: listing tools needs no API access.
func TestStdioBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	bin := filepath.Join(t.TempDir(), "wow-forever-mcp")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Fatalf("build: %v", err)
	}
	cmd := exec.Command(bin)
	cmd.Env = []string{
		"BLIZZARD_CLIENT_ID=test-id",
		"BLIZZARD_CLIENT_SECRET=" + fakeSecret,
		"WOW_LOG_LEVEL=debug",
		"PATH=" + os.Getenv("PATH"),
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "stdio-test", Version: "test"}, nil)
	cs, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("connect: %v (stderr: %s)", err, stderr.String())
	}
	res, err := cs.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	if len(res.Tools) == 0 {
		t.Error("no tools")
	}
	// A tool error path that needs no network: invalid input.
	call, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "wow_get_character", Arguments: map[string]any{"character": "not valid"}})
	if err != nil || !call.IsError {
		t.Errorf("invalid input: err=%v result=%+v", err, call)
	}
	_ = cs.Close()
	if strings.Contains(stderr.String(), fakeSecret) {
		t.Error("stderr leaks the client secret")
	}
	if !strings.Contains(stderr.String(), "starting") {
		t.Errorf("expected logs on stderr, got %q", stderr.String())
	}
}
