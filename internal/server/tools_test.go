package server

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

var updateTools = flag.Bool("update-tools", false, "rewrite docs/tools.md")

func TestToolReference(t *testing.T) {
	var rows []string
	reads := map[string]bool{}
	for _, ro := range []bool{false, true} {
		session := connect(t, NewServer(&App{ReadOnly: ro, AllowWrites: !ro}))
		for tool, err := range session.Tools(context.Background(), nil) {
			if err != nil {
				t.Fatal(err)
			}
			a := tool.Annotations
			if a == nil || a.DestructiveHint == nil {
				t.Fatalf("%s lacks annotations", tool.Name)
			}
			expected := strings.HasPrefix(tool.Name, "list_") || strings.HasPrefix(tool.Name, "get_") || tool.Name == "describe_project" || tool.Name == "cloud_get" || tool.Name == "find_operations"
			if a.ReadOnlyHint != expected || ro && !expected {
				t.Fatalf("incorrect access for %s", tool.Name)
			}
			if ro {
				delete(reads, tool.Name)
				continue
			}
			if expected {
				reads[tool.Name] = true
			}
			rows = append(rows, fmt.Sprintf("| `%s` | %t | %t | %t | %s |", tool.Name, a.ReadOnlyHint, *a.DestructiveHint, a.IdempotentHint, tool.Description))
		}
	}
	if len(reads) > 0 {
		t.Fatal("missing read tools", reads)
	}
	sort.Strings(rows)
	const path = "../../docs/tools.md"
	doc := "# MCP tools\n\nGenerated with `go test ./internal/server -run TestToolReference -update-tools`.\nOnly tools marked read-only are registered with `--read-only`. Write tools (not read-only) register only with the explicit `--allow-writes` opt-in; `--read-only` always wins over it. Idempotence describes the intended effect of repeating identical arguments.\n\n| Tool | Read-only | Destructive | Idempotent | Purpose |\n| --- | --- | --- | --- | --- |\n" + strings.Join(rows, "\n") + "\n"
	if *updateTools {
		if err := os.WriteFile(path, []byte(doc), 0644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != doc {
		t.Fatal("regenerate docs/tools.md with go test ./internal/server -run TestToolReference -update-tools")
	}
}
