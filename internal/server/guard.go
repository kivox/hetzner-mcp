package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"
	"github.com/kivox/hetzner-mcp/internal/catalog"
)

// The one rule for destroying or overwriting something, shared by the typed
// tools and cloud_api: the caller repeats the live name of the target, and the
// matching protection is off. cloud_api applies it to every DELETE and to the
// POST operations below, whose value names the protection that blocks them
// ("" for none).
var guardedPosts = map[string]string{
	"rebuild_server":                        "rebuild",
	"reset_server_password":                 "",
	"reset_storage_box_password":            "",
	"reset_storage_box_subaccount_password": "",
	"rollback_storage_box_snapshot":         "",
}

func confirmDestroy(kind, name, confirm, protection string, protected bool) error {
	if confirm == "" || confirm != name {
		return fmt.Errorf("confirm_name %q does not match %s %q. Read it, then pass its exact name", confirm, kind, name)
	}
	if protected {
		return fmt.Errorf("%s %q has %s protection enabled. Disable protection first", kind, name, protection)
	}
	return nil
}

// guardCall applies the rule to a generic call, reading the target from Hetzner
// first. Nothing has been changed when it returns an error.
func guardCall(ctx context.Context, client *hcloud.Client, op catalog.Operation, path, confirm string) error {
	protection, guarded := guardedPosts[op.Operation]
	if op.Method == "DELETE" {
		protection, guarded = "delete", true
	}
	if !guarded {
		return nil
	}
	// An action is guarded by the resource it acts on.
	target, _, _ := strings.Cut(path, "/actions/")
	req, err := client.NewRequest(withBodyLimit(ctx, maxCloudBody), "GET", target, nil)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if _, err = client.Do(req, &buf); err != nil {
		return fmt.Errorf("nothing was changed: could not read %s to check confirm_name: %w", target, err)
	}
	kind, found, err := readTarget(buf.Bytes())
	if err != nil {
		return fmt.Errorf("nothing was changed: %s: %w", target, err)
	}
	// Record sets protect changes rather than deletion.
	protected := found.Protection[protection] || (op.Method == "DELETE" && found.Protection["change"])
	return confirmDestroy(kind, found.label(), confirm, protection, protected)
}

type guardTarget struct {
	ID          any             `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Protection  map[string]bool `json:"protection"`
}

// label is what confirm_name must repeat. Snapshot and backup images have no
// name, so their description stands in, and the id when both are empty.
func (t guardTarget) label() string {
	switch {
	case t.Name != "":
		return t.Name
	case t.Description != "":
		return t.Description
	}
	return fmt.Sprint(t.ID)
}

// readTarget unwraps {"server": {...}} and its siblings.
func readTarget(body []byte) (string, guardTarget, error) {
	var wrapper map[string]json.RawMessage
	if err := json.Unmarshal(body, &wrapper); err != nil || len(wrapper) != 1 {
		return "", guardTarget{}, fmt.Errorf("unexpected response, cannot check confirm_name")
	}
	for kind, raw := range wrapper {
		var found guardTarget
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber() // keep large ids exact
		if err := decoder.Decode(&found); err != nil || (found.ID == nil && found.Name == "") {
			break
		}
		return strings.ReplaceAll(kind, "_", " "), found, nil
	}
	return "", guardTarget{}, fmt.Errorf("unexpected response, cannot check confirm_name")
}
