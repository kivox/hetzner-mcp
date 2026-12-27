package server

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const secretWarning = "This result may contain a new credential. Do not repeat it or write it to logs."

func warnSecret(secret string) string {
	if secret != "" {
		return secretWarning
	}
	return ""
}

// isSecret names the reply fields that carry a credential. "key" is how a new
// inference token is returned, once.
func isSecret(field string) bool {
	switch field {
	case "key", "token", "secret", "wss_url":
		return true
	}
	return strings.HasSuffix(field, "password")
}

// salvage keeps what a reply about to be shortened must not lose: credentials,
// and the ids of its top-level objects.
func salvage(value any, depth int) (any, bool) {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range v {
			if isSecret(k) || (k == "id" && depth == 1) {
				out[k] = x
			} else if kept, ok := salvage(x, depth+1); ok {
				out[k] = kept
			}
		}
		return out, len(out) > 0
	case []any:
		var out []any
		for _, x := range v {
			if kept, ok := salvage(x, depth); ok {
				out = append(out, kept)
			}
		}
		return out, len(out) > 0
	}
	return nil, false
}

func containsSecret(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		for k, x := range v {
			if isSecret(k) || containsSecret(x) {
				return true
			}
		}
	case []any:
		for _, x := range v {
			if containsSecret(x) {
				return true
			}
		}
	}
	return false
}

func pageQuery(p page) map[string]string {
	opts := p.listOpts()
	q := map[string]string{"page": strconv.Itoa(opts.Page), "per_page": strconv.Itoa(opts.PerPage)}
	if opts.LabelSelector != "" {
		q["label_selector"] = opts.LabelSelector
	}
	return q
}

func (a *App) listStorageBoxes(ctx context.Context, _ *mcp.CallToolRequest, in page) (*mcp.CallToolResult, cloudOut, error) {
	return a.callCloud(ctx, "GET", "/storage_boxes", pageQuery(in), "", "")
}

type storageBoxIn struct {
	ID int64 `json:"id"`
}

func (a *App) getStorageBox(ctx context.Context, _ *mcp.CallToolRequest, in storageBoxIn) (*mcp.CallToolResult, cloudOut, error) {
	if in.ID <= 0 {
		return nil, cloudOut{}, fmt.Errorf("positive Storage Box id required")
	}
	return a.callCloud(ctx, "GET", fmt.Sprintf("/storage_boxes/%d", in.ID), nil, "", "")
}

type modelsIn struct {
	Page    int    `json:"page,omitempty"`
	PerPage int    `json:"per_page,omitempty"`
	Name    string `json:"name,omitempty"`
}

func (a *App) listInferenceModels(ctx context.Context, _ *mcp.CallToolRequest, in modelsIn) (*mcp.CallToolResult, cloudOut, error) {
	q := pageQuery(page{Page: in.Page, PerPage: in.PerPage})
	if in.Name != "" {
		q["name"] = in.Name
	}
	return a.callCloud(ctx, "GET", "/inference_models", q, "", "")
}
