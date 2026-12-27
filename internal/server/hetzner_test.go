package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"
)

func TestHetznerRoutes(t *testing.T) {
	cloud := fakeApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/servers" {
			t.Error("unexpected cloud request", r.URL)
		}
		writeJSON(w, map[string]any{"servers": []any{}})
	})
	other := fakeApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing auth")
		}
		switch r.URL.Path {
		case "/storage_boxes":
			if r.URL.Query().Get("label_selector") != "env=test" {
				t.Error(r.URL)
			}
		case "/inference_models":
			if r.URL.Query().Get("page") != "2" {
				t.Error(r.URL)
			}
		case "/inference_tokens":
			if r.Method != "POST" {
				t.Error(r.Method)
			}
			writeJSON(w, map[string]any{"inference_token": map[string]any{"value": "new"}})
			return
		case "/storage_boxes/12", "/storage_boxes/12/subaccounts", "/storage_boxes/12/snapshots":
		default:
			t.Error(r.URL)
		}
		writeJSON(w, map[string]any{"path": r.URL.Path})
	})
	cloud.Hetzner = other.Client
	s := connect(t, NewServer(cloud))
	for _, tc := range []struct {
		name string
		args map[string]any
		path string
	}{
		{"list_storage_boxes", map[string]any{"label_selector": "env=test"}, "/storage_boxes"},
		{"get_storage_box", map[string]any{"id": 12}, "/storage_boxes/12"},
		{"list_inference_models", map[string]any{"page": 2}, "/inference_models"},
		{"cloud_get", map[string]any{"path": "/v1/storage_boxes/12/subaccounts"}, "/storage_boxes/12/subaccounts"},
		{"cloud_get", map[string]any{"path": "/storage_boxes/12/snapshots"}, "/storage_boxes/12/snapshots"},
	} {
		var out cloudOut
		structured(t, callTool(t, s, tc.name, tc.args), &out)
		if out.Body.(map[string]any)["path"] != tc.path {
			t.Error(tc.name, out)
		}
	}
	var found findOut
	structured(t, callTool(t, s, "find_operations", map[string]any{"query": "inference models"}), &found)
	if len(found.Operations) == 0 || found.Operations[0].BaseURL != hcloud.HetznerEndpoint {
		t.Fatal(found)
	}
	var out cloudOut
	structured(t, callTool(t, s, "cloud_api", map[string]any{"method": "POST", "path": "/inference_tokens", "body": "{}"}), &out)
	if out.Warning != secretWarning {
		t.Fatal(out)
	}
	if !containsSecret([]any{map[string]any{"root_password": "new"}}) {
		t.Fatal("password missed")
	}
	for _, p := range []string{"/storage_boxes/%2e%2e", "/storage_boxes/1%2fsnapshots", "//host", "/storage_boxes/."} {
		if _, err := normalizeCloudPath(p); err == nil {
			t.Error(p)
		}
	}
}

func TestFixedEndpoints(t *testing.T) {
	cloud, other := NewClients("fake")
	for c, base := range map[*hcloud.Client]string{cloud: hcloud.Endpoint, other: hcloud.HetznerEndpoint} {
		r, err := c.NewRequest(context.Background(), "GET", "/test", nil)
		if err != nil || r.URL.String() != base+"/test" {
			t.Fatal("wrong endpoint")
		}
	}
}

func TestAPIRedirectRefused(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("followed redirect")
			return
		}
		http.Redirect(w, r, "/redirected", http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	resp, err := apiHTTPClient().Get(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusTemporaryRedirect {
		t.Fatal(resp.Status)
	}
}
