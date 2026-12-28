package server

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const instructions = `You are talking to the Hetzner Cloud MCP server for one project.
The server authenticates and performs every HTTP request. Never pass an API token, an Authorization header, or a host name.

Read before you change anything. Use list or get tools, then act on the id and name they return.
delete tools, rebuild_server, set_firewall_rules, server_backup disable (it deletes all backups), and destructive cloud_api calls require confirm_name to equal the live resource name.
If a result carries error, Hetzner may have made the change: keep its ids and passwords and follow that text.
Prefer server_power action "shutdown" (graceful) over "poweroff" (hard).
create_server and power actions wait until Hetzner finishes unless you set wait to false. A root password is returned only when the server was created without an SSH key. Never repeat or log passwords, console URLs or inference tokens.
When no dedicated tool exists, call find_operations. Then cloud_get for a GET, or cloud_api for POST, PUT, or DELETE. Copy the path. A /v1 prefix is accepted. The server sends the request.
If incomplete or next_page is set, call again with that page. The first page is not the whole project.
If rate_limit.slow_down is true, stop and wait instead of retrying.
If protection.delete is true, do not call a delete tool. If protection.rebuild is true, do not call rebuild_server. Disable protection first.`

// App is the authenticated Hetzner client shared by every tool.
type App struct {
	Client   *hcloud.Client
	Hetzner  *hcloud.Client
	ReadOnly bool

	// AllowWrites is the explicit operator opt-in for write tools. Read-only
	// always wins: with ReadOnly set, no write tool registers or runs.
	AllowWrites bool

	waitLimit time.Duration // 0 means actionTimeout
}

const actionTimeout = 3 * time.Minute

// NewServer builds the MCP server. Client may be nil; tool calls then explain
// that the server has no project token. Listing tools still works.
func NewServer(app *App) *mcp.Server {
	if app == nil {
		app = &App{}
	}
	guide := instructions
	switch {
	case app.ReadOnly:
		guide = "Read-only session. Use list and get tools. For other GET operations use find_operations then cloud_get. Never pass or repeat credentials. Follow pagination and rate limits."
	case !app.allowWrites():
		guide = "Write tools are disabled in this session. Use list and get tools, find_operations and cloud_get. Start the server with --allow-writes to enable write tools. Never pass or repeat credentials. Follow pagination and rate limits."
	}
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "mcp-hetzner",
		Version: Version,
		Title:   "Hetzner Cloud",
	}, &mcp.ServerOptions{Instructions: guide})
	app.register(s)
	return s
}

func (a *App) api() (*hcloud.Client, error) {
	if a == nil || a.Client == nil {
		return nil, errors.New("this MCP server has no Hetzner token. Set HCLOUD_TOKEN or run hcloud context create. Do not pass a token into a tool")
	}
	return a.Client, nil
}

// outcome is embedded in the result of every tool that waits for Hetzner.
type outcome struct {
	Error string `json:"error,omitempty" jsonschema:"Set when Hetzner accepted the change but it was not confirmed. Follow this text instead of repeating the call."`
}

// confirm waits for a change Hetzner has already accepted. A failed wait must
// not drop the result, which may hold the only copy of a one-time password and
// of the new ids. So it marks the result as an error instead of returning one.
func (a *App) confirm(ctx context.Context, wait *bool, out *outcome, actions ...*hcloud.Action) *mcp.CallToolResult {
	if !wantWait(wait) {
		return nil
	}
	err := a.wait(ctx, actions...)
	if err == nil {
		return nil
	}
	out.Error = err.Error()
	return &mcp.CallToolResult{IsError: true}
}

func (a *App) wait(ctx context.Context, actions ...*hcloud.Action) error {
	var live []*hcloud.Action
	var ids []int64
	for _, action := range actions {
		if action != nil {
			live = append(live, action)
			ids = append(ids, action.ID)
		}
	}
	if len(live) == 0 {
		return nil
	}
	limit := a.waitLimit
	if limit == 0 {
		limit = actionTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	err := a.Client.Action.WaitFor(ctx, live...)
	if err == nil {
		return nil
	}
	var failed hcloud.ActionError
	if errors.As(err, &failed) && failed.Action() != nil {
		return fmt.Errorf("action %d failed: %w. Keep the ids and any password in this result: what the call created may exist. Read the resource before you retry", failed.Action().ID, err)
	}
	reason := "the action status could not be read"
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		reason = fmt.Sprintf("Hetzner had not finished after %s", limit)
	case errors.Is(ctx.Err(), context.Canceled):
		reason = "the request was cancelled"
	}
	return fmt.Errorf("not confirmed: %s, and action(s) %v may still be running. Keep the ids and any password in this result, check each action with get_action, and do not repeat the call: %w", reason, ids, err)
}

func readOnly(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, DestructiveHint: boolPtr(false), IdempotentHint: true}
}

// creates marks a tool that produces something new on every call, either a
// resource or a one-time credential. Calling it twice yields two results, so it
// must not be advertised as idempotent.
func creates(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, DestructiveHint: boolPtr(false), IdempotentHint: false}
}

func destructive(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, DestructiveHint: boolPtr(true)}
}

func boolPtr(v bool) *bool { return &v }
