package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/hetznercloud/hcloud-go/v2/hcloud"
)

// NewClients fixes each API to its own endpoint.
// The timeout bounds one request. Action polling issues a new request per tick,
// so a long create is not cut off by this deadline. hcloud-go already retries
// rate limits and transient failures.
func NewClients(token string) (*hcloud.Client, *hcloud.Client) {
	httpClient := apiHTTPClient()
	makeClient := func(endpoint string) *hcloud.Client {
		return hcloud.NewClient(
			hcloud.WithToken(token),
			hcloud.WithApplication("mcp-hetzner", Version),
			hcloud.WithHTTPClient(httpClient),
			hcloud.WithEndpoint(endpoint),
		)
	}
	return makeClient(hcloud.Endpoint), makeClient(hcloud.HetznerEndpoint)
}

// Never forward an authenticated request to a Location supplied by a response.
func apiHTTPClient() *http.Client {
	return &http.Client{
		Transport:     apiTransport{http.DefaultTransport},
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// apiTransport covers what hcloud cannot: it says that a change may have
// happened when no reply came, and it bounds a response while it is read
// (hcloud reads a whole body before handing it over). A request opts into the
// bound with withBodyLimit.
type apiTransport struct{ next http.RoundTripper }

type bodyLimitKey struct{}

func withBodyLimit(ctx context.Context, limit int) context.Context {
	return context.WithValue(ctx, bodyLimitKey{}, limit)
}

func (t apiTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil {
		if req.Method != http.MethodGet {
			err = fmt.Errorf("no reply from Hetzner, so the change may still have been made. Read the resource before you repeat the call: %w", err)
		}
		return nil, err
	}
	if limit, ok := req.Context().Value(bodyLimitKey{}).(int); ok {
		resp.Body = &cappedBody{ReadCloser: resp.Body, left: limit, write: req.Method != http.MethodGet}
	}
	return resp, nil
}

const previewBytes = 1024

type oversizeError struct {
	head     []byte
	kept     any
	complete bool
}

func (*oversizeError) Error() string { return "response is too large" }

type cappedBody struct {
	io.ReadCloser
	left   int
	write  bool
	prefix []byte
}

func (c *cappedBody) Read(p []byte) (int, error) {
	if len(p) > c.left+1 {
		p = p[:c.left+1] // one byte past the limit proves it was exceeded
	}
	n, err := c.ReadCloser.Read(p)
	room := previewBytes - len(c.prefix)
	if c.write {
		room = n
	}
	if room > 0 {
		c.prefix = append(c.prefix, p[:min(n, room)]...)
	}
	if n > c.left {
		large := &oversizeError{head: c.prefix[:previewBytes]}
		if c.write {
			large.kept, large.complete = scanWrite(io.MultiReader(bytes.NewReader(c.prefix), stallReader{c.ReadCloser}), maxScanBytes)
		}
		return c.left, large
	}
	c.left -= n
	return n, err
}
