package server

import (
	"context"
	"strings"
	"testing"
)

// The write gate is an explicit operator opt-in: with a default App no write
// tool may register, and --read-only always wins over --allow-writes.
func toolNamesFor(t *testing.T, app *App) []string {
	t.Helper()
	session := connect(t, NewServer(app))
	var names []string
	for tool, err := range session.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, tool.Name)
	}
	return names
}

func TestWritesNeedExplicitOptIn(t *testing.T) {
	names := toolNamesFor(t, &App{})
	for _, want := range []string{"list_servers", "get_server", "cloud_get", "find_operations", "describe_project"} {
		if !contains(names, want) {
			t.Fatalf("read tool %s must stay registered by default, have %v", want, names)
		}
	}
	for _, banned := range []string{"create_server", "delete_server", "cloud_api", "create_ssh_key", "set_firewall_rules"} {
		if contains(names, banned) {
			t.Fatalf("write tool %s must not register without --allow-writes", banned)
		}
	}
}

func TestAllowWritesRegistersWriteTools(t *testing.T) {
	names := toolNamesFor(t, &App{AllowWrites: true})
	for _, want := range []string{"create_server", "delete_server", "cloud_api", "create_ssh_key", "set_firewall_rules"} {
		if !contains(names, want) {
			t.Fatalf("write tool %s must register with --allow-writes, have %v", want, names)
		}
	}
}

func TestReadOnlyWinsOverAllowWrites(t *testing.T) {
	names := toolNamesFor(t, &App{ReadOnly: true, AllowWrites: true})
	for _, banned := range []string{"create_server", "delete_server", "cloud_api"} {
		if contains(names, banned) {
			t.Fatalf("write tool %s must not register in read-only mode even with --allow-writes", banned)
		}
	}
	if !contains(names, "cloud_get") || !contains(names, "list_servers") {
		t.Fatalf("read tools must stay registered in read-only mode, have %v", names)
	}
}

func TestCloudAPIRejectsWithoutOptIn(t *testing.T) {
	app := &App{}
	_, _, err := app.cloudAPI(context.Background(), nil, cloudIn{Method: "POST", Path: "/servers"})
	if err == nil || !strings.Contains(err.Error(), "allow-writes") {
		t.Fatalf("cloudAPI without the opt-in must refuse with an --allow-writes hint, got %v", err)
	}
	// Read-only mode refuses with its own message: the flag, not a missing
	// opt-in, is the cause.
	ro := &App{ReadOnly: true, AllowWrites: true}
	_, _, err = ro.cloudAPI(context.Background(), nil, cloudIn{Method: "POST", Path: "/servers"})
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("cloudAPI in read-only mode must refuse with a read-only message, got %v", err)
	}
	// The raw shared path stays reachable for cloud_get; only cloudAPI gates.
	if _, _, err := app.callCloud(context.Background(), "GET", "/servers", nil, "", ""); err == nil || strings.Contains(err.Error(), "allow-writes") {
		t.Fatalf("callCloud GET must not hit the write gate, got %v", err)
	}
}
