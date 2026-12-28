package main

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Run the real stdio entry point in a child with no inherited credentials.
func TestReadOnlyStdio(t *testing.T) {
	if os.Getenv("TEST_MCP_CHILD") == "1" {
		os.Args = append([]string{"mcp-hetzner"}, flag.Args()...)
		flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
		main()
		os.Exit(0)
	}
	for _, tc := range []struct {
		name, env, writes string
		args              []string
		write             bool
	}{
		{"default", "", "", nil, false},
		{"flag", "", "", []string{"--read-only"}, false},
		{"environment", "true", "", nil, false},
		{"allow-writes", "", "", []string{"--allow-writes"}, true},
		{"allow-writes-env", "", "true", nil, true},
		{"read-only-wins", "", "", []string{"--read-only", "--allow-writes"}, false},
		{"read-only-env-wins", "true", "true", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestReadOnlyStdio$", "--"}, tc.args...)...)
			cmd.Env = []string{"TEST_MCP_CHILD=1", "MCP_READ_ONLY=" + tc.env, "MCP_ALLOW_WRITES=" + tc.writes, "HCLOUD_TOKEN=fake"}
			c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "dev"}, nil)
			session, err := c.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			names := map[string]bool{}
			for tool, err := range session.Tools(ctx, nil) {
				if err != nil {
					t.Fatal(err)
				}
				names[tool.Name] = true
			}
			if !names["cloud_get"] || names["cloud_api"] != tc.write || names["delete_server"] != tc.write || names["create_server"] != tc.write {
				t.Fatal(names)
			}
		})
	}
}

// sse was never served; the old alias silently started streamable HTTP.
func TestUnknownTransportIsRefused(t *testing.T) {
	if os.Getenv("TEST_MCP_CHILD") == "1" {
		os.Args = []string{"mcp-hetzner", "--transport", "sse", "--port", "0"}
		flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
		main()
		os.Exit(0)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestUnknownTransportIsRefused$")
	cmd.Env = []string{"TEST_MCP_CHILD=1", "HCLOUD_TOKEN=fake"}
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), `unknown transport "sse"`) {
		t.Fatalf("err=%v output=%s", err, out)
	}
}
