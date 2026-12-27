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

// The one rule for destroying data or resetting a password, shared by the typed
// tools and cloud_api: the caller repeats the live name of the target, and the
// matching protection is off. cloud_api applies it to every DELETE and to the
// POST operations below, whose value names the protection that blocks them.
// docs/security.md lists what is left open, and why.
var guardedPosts = map[string]string{
	"delete_load_balancer_service":          "delete",
	"disable_server_backup":                 "delete", // deletes every backup
	"enable_storage_box_snapshot_plan":      "delete", // a lower maximum deletes snapshots
	"import_zone_zonefile":                  "delete",
	"rebuild_server":                        "rebuild",
	"remove_zone_rrset_records":             "delete",
	"reset_server_password":                 "delete",
	"reset_storage_box_password":            "delete",
	"reset_storage_box_subaccount_password": "delete",
	"rollback_storage_box_snapshot":         "delete",
	"set_firewall_rules":                    "delete",
	"set_zone_rrset_records":                "delete",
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
	target := guardedPath(op.Method, path)
	kind, found, err := readResource(ctx, client, target)
	if err != nil {
		return err
	}
	// Record sets have change protection instead of delete protection.
	if found.Protection["change"] {
		protection = "change"
	}
	if err = confirmDestroy(kind, found.label(), confirm, protection, found.Protection[protection]); err != nil {
		return err
	}
	// A Storage Box's delete protection covers its snapshots and subaccounts.
	parts := strings.Split(target, "/")
	if len(parts) > 3 && parts[1] == "storage_boxes" {
		_, box, err := readResource(ctx, client, strings.Join(parts[:3], "/"))
		if err != nil {
			return err
		}
		if box.Protection["delete"] {
			return fmt.Errorf("storage box %q has delete protection enabled. Disable protection first", box.label())
		}
	}
	return nil
}

// guardedPath is the resource a guarded call destroys or changes. Only a POST
// ends in an action; a DELETE names its target, which may itself be called
// "actions" (a DNS record set can).
func guardedPath(method, path string) string {
	if method == "POST" {
		if i := strings.LastIndex(path, "/actions/"); i >= 0 {
			return path[:i]
		}
	}
	return path
}

func readResource(ctx context.Context, client *hcloud.Client, path string) (string, guardTarget, error) {
	req, err := client.NewRequest(withBodyLimit(ctx, maxCloudBody), "GET", path, nil)
	if err != nil {
		return "", guardTarget{}, err
	}
	var buf bytes.Buffer
	if _, err = client.Do(req, &buf); err != nil {
		return "", guardTarget{}, fmt.Errorf("nothing was changed: could not read %s to check it first: %w", path, err)
	}
	kind, found, err := readTarget(buf.Bytes())
	if err != nil {
		return "", guardTarget{}, fmt.Errorf("nothing was changed: %s: %w", path, err)
	}
	return kind, found, nil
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
