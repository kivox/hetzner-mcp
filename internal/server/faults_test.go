package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"
	"github.com/kivox/hetzner-mcp/internal/catalog"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// quickApp is fakeApp with fast action polling and the production HTTP client.
func quickApp(t *testing.T, handler http.HandlerFunc) *App {
	t.Helper()
	api := httptest.NewServer(handler)
	t.Cleanup(api.Close)
	client := hcloud.NewClient(
		hcloud.WithToken("test-token"),
		hcloud.WithEndpoint(api.URL),
		hcloud.WithHTTPClient(apiHTTPClient()),
		hcloud.WithPollOpts(hcloud.PollOpts{BackoffFunc: hcloud.ConstantBackoff(time.Millisecond)}),
	)
	return &App{Client: client, Hetzner: client, AllowWrites: true}
}

// changes serves every mutation that starts an action. Action 5 then reports
// whatever poll returns.
func changes(poll func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		server := serverFixture()
		server["status"] = "off" // rescue needs a stopped server
		server["protection"] = map[string]any{"delete": false, "rebuild": false}
		running := actionFixture(5, "running")
		switch r.Method + " " + r.URL.Path {
		case "GET /actions":
			poll(w, r)
		case "GET /servers/1":
			writeJSON(w, map[string]any{"server": server})
		case "GET /server_types":
			writeJSON(w, map[string]any{"server_types": []any{server["server_type"]}})
		case "GET /images":
			writeJSON(w, map[string]any{"images": []any{server["image"]}})
		case "GET /images/1":
			writeJSON(w, map[string]any{"image": server["image"]})
		case "POST /servers":
			writeJSON(w, map[string]any{"server": server, "action": running,
				"next_actions": []any{actionFixture(6, "running")}, "root_password": "once"})
		case "DELETE /servers/1", "POST /servers/1/actions/rebuild", "POST /servers/1/actions/enable_rescue":
			writeJSON(w, map[string]any{"action": running, "root_password": "once"})
		case "POST /servers/1/actions/request_console":
			writeJSON(w, map[string]any{"action": running, "password": "once", "wss_url": "wss://console.invalid/x"})
		case "POST /volumes":
			writeJSON(w, map[string]any{"action": running, "next_actions": []any{actionFixture(6, "running")},
				"volume": map[string]any{"id": 77, "name": "data", "size": 10, "protection": map[string]any{"delete": false}}})
		default:
			http.NotFound(w, r)
		}
	}
}

func pollAs(status string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		action := actionFixture(5, status)
		if status == "error" {
			action["error"] = map[string]any{"code": "action_failed", "message": "boom"}
		}
		writeJSON(w, map[string]any{"actions": []any{action}})
	}
}

var createArgs = map[string]any{"name": "web", "server_type": "cx23", "image": "ubuntu-24.04"}

func TestFailedOrSlowWaitKeepsSecretsAndIDs(t *testing.T) {
	cases := []struct {
		tool string
		args map[string]any
		want []string
	}{
		{"create_server", createArgs, []string{`"root_password":"once"`, `"server":{"id":1`, `"id":5`, `"next_actions":[`, `"id":6`}},
		{"rebuild_server", map[string]any{"id": 1, "confirm_name": "web"}, []string{`"root_password":"once"`, `"id":5`}},
		{"enable_server_rescue", map[string]any{"id": 1}, []string{`"root_password":"once"`, `"id":5`}},
		{"request_console", map[string]any{"id": 1}, []string{`"password":"once"`, `"wss_url":"wss://console.invalid/x"`, `"id":5`}},
		{"create_volume", map[string]any{"name": "data", "size": 10, "server_id": 1}, []string{`"id":77`, `"id":5`, `"next_actions":[`, `"id":6`}},
		{"delete_server", map[string]any{"id": 1, "confirm_name": "web"}, []string{`"deleted":false`, `"id":5`}},
	}
	for _, mode := range []struct {
		name, status, says string
		limit              time.Duration
	}{
		{"failed", "error", "action 5 failed", 0},
		{"timed out", "running", "action(s) [5] may still be running", 50 * time.Millisecond},
	} {
		app := quickApp(t, changes(pollAs(mode.status)))
		app.waitLimit = mode.limit
		session := connect(t, NewServer(app))
		for _, tc := range cases {
			t.Run(mode.name+"/"+tc.tool, func(t *testing.T) {
				result := callTool(t, session, tc.tool, tc.args)
				text := toolText(result)
				if !result.IsError {
					t.Fatalf("not marked as an error: %s", text)
				}
				for _, want := range append(tc.want, mode.says) {
					if !strings.Contains(text, want) {
						t.Errorf("missing %s in %s", want, text)
					}
				}
			})
		}
	}
}

// A client that cancels stops listening, so this drives the handlers directly.
func TestCancelledWaitMayStillBeRunning(t *testing.T) {
	for _, name := range []string{"create_server", "request_console"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			app := quickApp(t, changes(func(w http.ResponseWriter, r *http.Request) {
				cancel()
				<-r.Context().Done()
			}))
			var (
				res             *mcp.CallToolResult
				message, secret string
				err             error
			)
			if name == "create_server" {
				var out createServerOut
				res, out, err = app.createServer(ctx, nil, createServerIn{Name: "web", ServerType: "cx23", Image: "ubuntu-24.04"})
				message, secret = out.Error, out.RootPassword
			} else {
				var out consoleOut
				res, out, err = app.requestConsole(ctx, nil, consoleIn{ID: 1})
				message, secret = out.Error, out.Password
			}
			if err != nil || res == nil || !res.IsError || secret != "once" {
				t.Fatalf("res=%v err=%v secret=%q", res, err, secret)
			}
			for _, want := range []string{"cancelled", "[5] may still be running", "do not repeat"} {
				if !strings.Contains(message, want) {
					t.Errorf("missing %q in %q", want, message)
				}
			}
			if strings.Contains(message, "did not succeed") {
				t.Error(message)
			}
		})
	}
}

func TestGenericCallGuards(t *testing.T) {
	object := func(kind, name string, protection map[string]any) map[string]any {
		return map[string]any{kind: map[string]any{"id": 1, "name": name, "protection": protection}}
	}
	targets := map[string]map[string]any{
		"/servers/1":                          object("server", "web", map[string]any{"delete": false, "rebuild": false}),
		"/servers/2":                          object("server", "kept", map[string]any{"delete": true, "rebuild": true}),
		"/volumes/1":                          object("volume", "data", map[string]any{"delete": false}),
		"/ssh_keys/1":                         object("ssh_key", "deploy", nil),
		"/storage_boxes/1":                    object("storage_box", "box", map[string]any{"delete": false}),
		"/storage_boxes/2":                    object("storage_box", "vault", map[string]any{"delete": true}),
		"/storage_boxes/1/subaccounts/3":      object("subaccount", "sub", nil),
		"/storage_boxes/1/snapshots/4":        object("snapshot", "snap", nil),
		"/inference_tokens/1":                 object("inference_token", "bot", nil),
		"/zones/example.com/rrsets/@/A":       object("rrset", "@", map[string]any{"change": false}),
		"/zones/example.com/rrsets/www/A":     object("rrset", "www", map[string]any{"change": true}),
		"/firewalls/1":                        object("firewall", "edge", nil),
		"/load_balancers/1":                   object("load_balancer", "lb", map[string]any{"delete": false}),
		"/zones/example.com":                  object("zone", "example.com", map[string]any{"delete": false}),
		"/zones/kept.example":                 object("zone", "kept.example", map[string]any{"delete": true}),
		"/zones/example.com/rrsets/actions/A": object("rrset", "actions", map[string]any{"change": false}),
		"/storage_boxes/2/subaccounts/3":      object("subaccount", "sub", nil),
		"/storage_boxes/2/snapshots/4":        object("snapshot", "snap", nil),
		"/images/9":                           {"image": map[string]any{"id": 9, "name": nil, "description": "nightly", "protection": map[string]any{"delete": false}}},
	}
	var sent []string
	app := quickApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if body, ok := targets[r.URL.Path]; ok {
				writeJSON(w, body)
				return
			}
			http.NotFound(w, r)
			return
		}
		sent = append(sent, r.Method+" "+r.URL.Path)
		writeJSON(w, map[string]any{})
	})
	session := connect(t, NewServer(app))

	for _, tc := range []struct {
		method, path, confirm string
		allowed               bool
	}{
		{"DELETE", "/servers/1", "", false},
		{"DELETE", "/servers/1", "db", false},
		{"DELETE", "/servers/1", "web", true},
		{"DELETE", "/servers/2", "kept", false},
		{"POST", "/servers/1/actions/rebuild", "", false},
		{"POST", "/servers/1/actions/rebuild", "web", true},
		{"POST", "/servers/2/actions/rebuild", "kept", false},
		{"POST", "/servers/1/actions/reset_password", "", false},
		{"POST", "/servers/1/actions/reset_password", "web", true},
		{"DELETE", "/volumes/1", "", false},
		{"DELETE", "/volumes/1", "data", true},
		{"DELETE", "/ssh_keys/1", "", false},
		{"DELETE", "/ssh_keys/1", "deploy", true},
		{"DELETE", "/storage_boxes/1", "", false},
		{"DELETE", "/storage_boxes/1", "box", true},
		{"DELETE", "/storage_boxes/2", "vault", false},
		{"POST", "/storage_boxes/1/actions/rollback_snapshot", "", false},
		{"POST", "/storage_boxes/1/actions/rollback_snapshot", "box", true},
		{"POST", "/storage_boxes/1/actions/reset_password", "", false},
		{"POST", "/storage_boxes/1/actions/reset_password", "box", true},
		{"DELETE", "/storage_boxes/1/subaccounts/3", "", false},
		{"DELETE", "/storage_boxes/1/subaccounts/3", "sub", true},
		{"POST", "/storage_boxes/1/subaccounts/3/actions/reset_subaccount_password", "", false},
		{"POST", "/storage_boxes/1/subaccounts/3/actions/reset_subaccount_password", "sub", true},
		{"DELETE", "/storage_boxes/1/snapshots/4", "", false},
		{"DELETE", "/storage_boxes/1/snapshots/4", "snap", true},
		{"DELETE", "/inference_tokens/1", "", false},
		{"DELETE", "/inference_tokens/1", "bot", true},
		{"DELETE", "/zones/example.com/rrsets/@/A", "@", true},
		{"DELETE", "/zones/example.com/rrsets/www/A", "www", false},
		{"DELETE", "/images/9", "", false},
		{"DELETE", "/images/9", "nightly", true},
		{"POST", "/servers/1/actions/disable_backup", "", false},
		{"POST", "/servers/1/actions/disable_backup", "web", true},
		{"POST", "/servers/2/actions/disable_backup", "kept", false},
		{"POST", "/servers/2/actions/reset_password", "kept", false},
		{"POST", "/storage_boxes/2/actions/reset_password", "vault", false},
		{"POST", "/storage_boxes/2/actions/rollback_snapshot", "vault", false},
		{"POST", "/storage_boxes/2/subaccounts/3/actions/reset_subaccount_password", "sub", false},
		{"DELETE", "/storage_boxes/2/subaccounts/3", "sub", false},
		{"DELETE", "/storage_boxes/2/snapshots/4", "snap", false},
		{"POST", "/storage_boxes/1/actions/enable_snapshot_plan", "", false},
		{"POST", "/storage_boxes/1/actions/enable_snapshot_plan", "box", true},
		{"DELETE", "/zones/example.com/rrsets/actions/A", "actions", true},
		{"POST", "/zones/example.com/rrsets/actions/A/actions/set_records", "", false},
		{"POST", "/zones/example.com/rrsets/actions/A/actions/set_records", "actions", true},
		{"POST", "/zones/example.com/rrsets/www/A/actions/remove_records", "www", false},
		{"POST", "/zones/example.com/actions/import_zonefile", "", false},
		{"POST", "/zones/example.com/actions/import_zonefile", "example.com", true},
		{"POST", "/zones/kept.example/actions/import_zonefile", "kept.example", false},
		{"POST", "/firewalls/1/actions/set_rules", "", false},
		{"POST", "/firewalls/1/actions/set_rules", "edge", true},
		{"POST", "/load_balancers/1/actions/delete_service", "", false},
		{"POST", "/load_balancers/1/actions/delete_service", "lb", true},
		{"DELETE", "/networks/8", "gone", false}, // unreadable target
		{"POST", "/servers/1/actions/reboot", "", true},
	} {
		sent = nil
		args := map[string]any{"method": tc.method, "path": tc.path}
		if tc.confirm != "" {
			args["confirm_name"] = tc.confirm
		}
		result := callTool(t, session, "cloud_api", args)
		if result.IsError == tc.allowed || (len(sent) == 1) != tc.allowed {
			t.Errorf("%s %s confirm=%q: allowed=%v sent=%v %s", tc.method, tc.path, tc.confirm, tc.allowed, sent, toolText(result))
		}
	}
}

// A guard reads the target first, so every guarded operation needs a readable
// one, and a misspelt operation name would silently guard nothing.
func TestEveryGuardedOperationHasAReadableTarget(t *testing.T) {
	ops, err := catalog.All()
	if err != nil {
		t.Fatal(err)
	}
	gets, names := map[string]bool{}, map[string]bool{}
	for _, op := range ops {
		names[op.Operation] = true
		if op.Method == http.MethodGet {
			gets[op.Path] = true
		}
	}
	for name := range guardedPosts {
		if !names[name] {
			t.Errorf("%s is not in the catalogue", name)
		}
	}
	for _, op := range ops {
		_, guarded := guardedPosts[op.Operation]
		if op.Method != http.MethodDelete && !guarded {
			continue
		}
		if target := guardedPath(op.Method, op.Path); !gets[target] {
			t.Errorf("%s: no GET %s", op.Operation, target)
		}
	}
}

func TestPathIDsMatchTheirKind(t *testing.T) {
	var requests int
	app := quickApp(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		writeJSON(w, map[string]any{})
	})
	session := connect(t, NewServer(app))
	for _, path := range []string{"/servers/web", "/ssh_keys/1%2F2", "/servers/1;x", "/storage_boxes/1/snapshots/nightly", "/zones/example.com/rrsets/www/BOGUS"} {
		if result := callTool(t, session, "cloud_get", map[string]any{"path": path}); !result.IsError {
			t.Errorf("accepted %s", path)
		}
	}
	if requests != 0 {
		t.Fatalf("%d refused paths were sent", requests)
	}
	for _, path := range []string{"/servers/42", "/certificates/actions", "/zones/example.com", "/zones/42/rrsets/_sip._tcp/SRV", "/zones/example.com/rrsets/*.dev/A"} {
		if result := callTool(t, session, "cloud_get", map[string]any{"path": path}); result.IsError {
			t.Errorf("refused %s: %s", path, toolText(result))
		}
	}
}

// A dropped connection leaves no HTTP response; it must be reported, not panic.
func TestGenericCallWithoutAReply(t *testing.T) {
	app := quickApp(t, func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	session := connect(t, NewServer(app))
	write := callTool(t, session, "cloud_api", map[string]any{"method": "POST", "path": "/storage_boxes", "body": "{}"})
	if !write.IsError || !strings.Contains(toolText(write), "may still have been made") {
		t.Fatal(toolText(write))
	}
	typed := callTool(t, session, "create_ssh_key", map[string]any{"name": "k", "public_key": "ssh-ed25519 AAAA"})
	if !typed.IsError || !strings.Contains(toolText(typed), "may still have been made") {
		t.Fatal(toolText(typed))
	}
	for _, name := range []string{"list_storage_boxes", "list_inference_models"} {
		if read := callTool(t, session, name, map[string]any{}); !read.IsError {
			t.Fatal(name, toolText(read))
		}
	}
}

// The server sends more than the limit and then stalls. Only a bound applied
// while reading can answer before the client gives up.
func TestGenericResponseIsBoundedWhileReading(t *testing.T) {
	release := make(chan struct{})
	app := quickApp(t, func(w http.ResponseWriter, r *http.Request) {
		size := maxCloudBody
		if r.Method != http.MethodGet {
			size = 8 << 20
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"early","x":"` + strings.Repeat("a", size)))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	t.Cleanup(func() { close(release) })
	for method, says := range map[string]string{"GET": "per_page", "POST": "do not repeat"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		start := time.Now()
		body := ""
		if method == "POST" {
			body = "{}"
		}
		res, out, err := app.callCloud(ctx, method, "/storage_boxes", nil, body, "")
		if method == "POST" && (!strings.Contains(out.Error, "credential may be missing") || !containsSecret(out.Body) || out.Warning != secretWarning) {
			t.Fatal("stalled response lost credential or warning")
		}
		if err != nil || res == nil || !out.Truncated || len(out.Text) != previewBytes || !strings.Contains(out.Error, says) {
			t.Fatalf("%s: truncated=%v text=%d error=%q err=%v", method, out.Truncated, len(out.Text), out.Error, err)
		}
		// The scan must bound its stall: it should answer well before the
		// 5s client timeout, proving the short idle stall fires.
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("%s: stall not bounded, took %v", method, elapsed)
		}
	}
}

func TestDeleteSSHKeyByName(t *testing.T) {
	deleted := false
	app := fakeApp(t, func(w http.ResponseWriter, r *http.Request) {
		key := map[string]any{"id": 4, "name": "deploy", "fingerprint": "aa:bb", "labels": map[string]any{}}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/ssh_keys" && r.URL.Query().Get("name") == "deploy":
			writeJSON(w, map[string]any{"ssh_keys": []any{key}})
		case r.Method == http.MethodDelete && r.URL.Path == "/ssh_keys/4":
			deleted = true
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	session := connect(t, NewServer(app))
	result := callTool(t, session, "delete_ssh_key", map[string]any{"confirm_name": "deploy"})
	if result.IsError || !deleted {
		t.Fatalf("deleted=%v %s", deleted, toolText(result))
	}
	update := callTool(t, session, "update_ssh_key", map[string]any{"id": 0, "name": "x"})
	if !update.IsError || strings.Contains(toolText(update), "confirm_name") {
		t.Fatal(toolText(update))
	}
}

// Every change is either guarded or named in the security guide with a reason,
// so a new operation in the catalogue cannot slip through unclassified.
func TestEveryChangeIsGuardedOrDocumented(t *testing.T) {
	guide, err := os.ReadFile("../../docs/security.md")
	if err != nil {
		t.Fatal(err)
	}
	ops, err := catalog.All()
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.Method != http.MethodPost || strings.HasPrefix(op.Operation, "create_") {
			continue
		}
		if !strings.Contains(string(guide), "`"+op.Operation+"`") {
			t.Errorf("docs/security.md does not name %s", op.Operation)
		}
	}
}

func TestTypedToolsThatDestroyNeedConfirmName(t *testing.T) {
	var sent []string
	app := fakeApp(t, func(w http.ResponseWriter, r *http.Request) {
		server := serverFixture()
		server["protection"] = map[string]any{"delete": false, "rebuild": false}
		kept := serverFixture()
		kept["id"], kept["name"] = 2, "kept"
		switch r.Method + " " + r.URL.Path {
		case "GET /servers/1":
			writeJSON(w, map[string]any{"server": server})
		case "GET /servers/2":
			writeJSON(w, map[string]any{"server": kept})
		case "GET /firewalls/3":
			writeJSON(w, map[string]any{"firewall": map[string]any{"id": 3, "name": "edge"}})
		case "POST /servers/1/actions/disable_backup":
			sent = append(sent, r.URL.Path)
			writeJSON(w, map[string]any{"action": actionFixture(5, "success")})
		case "POST /firewalls/3/actions/set_rules":
			sent = append(sent, r.URL.Path)
			writeJSON(w, map[string]any{"actions": []any{actionFixture(6, "success")}})
		default:
			http.NotFound(w, r)
		}
	})
	session := connect(t, NewServer(app))
	for _, tc := range []struct {
		tool    string
		args    map[string]any
		allowed bool
	}{
		{"server_backup", map[string]any{"id": 1, "action": "disable"}, false},
		{"server_backup", map[string]any{"id": 1, "action": "disable", "confirm_name": "db"}, false},
		{"server_backup", map[string]any{"id": 2, "action": "disable", "confirm_name": "kept"}, false},
		{"server_backup", map[string]any{"id": 1, "action": "disable", "confirm_name": "web"}, true},
		{"set_firewall_rules", map[string]any{"id": 3, "rules": []any{}}, false},
		{"set_firewall_rules", map[string]any{"id": 3, "rules": []any{}, "confirm_name": "db"}, false},
		{"set_firewall_rules", map[string]any{"id": 3, "rules": []any{}, "confirm_name": "edge"}, true},
	} {
		sent = nil
		result := callTool(t, session, tc.tool, tc.args)
		if result.IsError == tc.allowed || (len(sent) == 1) != tc.allowed {
			t.Errorf("%s %v: sent=%v %s", tc.tool, tc.args, sent, toolText(result))
		}
	}
}

// A write's one-time credential can sit anywhere in a reply too large to return.
func TestShortenedWriteKeepsCredentials(t *testing.T) {
	padding := `"padding":"` + strings.Repeat("a", 9<<20) + `"`
	app := quickApp(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/servers":
			_, _ = w.Write([]byte(`{` + padding + `,"server":{"id":7},"next_actions":[{"id":8}],"root_password":"once"}`))
		case "/inference_tokens":
			_, _ = w.Write([]byte(`{` + padding + `,"inference_token":{"id":9},"key":"once"}`))
		default:
			http.NotFound(w, r)
		}
	})
	session := connect(t, NewServer(app))
	for path, wants := range map[string][]string{
		"/servers":          {`"root_password":"once"`, `"server":{"id":7}`, `"next_actions":[{"id":8}]`},
		"/inference_tokens": {`"key":"once"`, `"inference_token":{"id":9}`},
	} {
		result := callTool(t, session, "cloud_api", map[string]any{"method": "POST", "path": path, "body": "{}"})
		text := toolText(result)
		if !result.IsError || len(text) > 8<<10 {
			t.Fatalf("%s: error=%v length=%d", path, result.IsError, len(text))
		}
		for _, want := range append(wants, secretWarning) {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing %s", path, want)
			}
		}
	}
}
