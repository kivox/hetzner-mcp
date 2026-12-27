package server

import (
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
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
