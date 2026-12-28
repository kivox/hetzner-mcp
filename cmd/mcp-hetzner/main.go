package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kivox/hetzner-mcp/internal/auth"
	"github.com/kivox/hetzner-mcp/internal/server"
)

func main() {
	ro, err := strconv.ParseBool(env("MCP_READ_ONLY", "false"))
	if err != nil {
		log.Fatal("MCP_READ_ONLY must be a boolean")
	}
	flag.BoolVar(&ro, "read-only", ro, "register only read tools")
	aw, err := strconv.ParseBool(env("MCP_ALLOW_WRITES", "false"))
	if err != nil {
		log.Fatal("MCP_ALLOW_WRITES must be a boolean")
	}
	flag.BoolVar(&aw, "allow-writes", aw, "register write tools; without this opt-in the server exposes no changes")
	transport := flag.String("transport", "stdio", "stdio or http. http is the streamable MCP endpoint.")
	host := flag.String("host", env("MCP_HOST", "127.0.0.1"), "HTTP listen host")
	port := flag.Int("port", envInt("MCP_PORT", 8080), "HTTP listen port")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(server.Version)
		return
	}

	app := &server.App{ReadOnly: ro, AllowWrites: aw}
	if ro && aw {
		fmt.Fprintln(os.Stderr, "mcp-hetzner: --read-only wins; --allow-writes is ignored")
	}
	token, source, err := auth.Resolve()
	if err != nil {
		fmt.Fprintf(os.Stderr, "mcp-hetzner: %s\n", err)
		fmt.Fprintf(os.Stderr, "mcp-hetzner: tools that call Hetzner will fail until a token is available\n")
	} else {
		app.Client, app.Hetzner = server.NewClients(token)
		fmt.Fprintf(os.Stderr, "mcp-hetzner: authenticated via %s\n", source)
	}

	mcpServer := server.NewServer(app)
	switch *transport {
	case "stdio":
		if err := mcpServer.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
			log.Fatal(err)
		}
	case "http":
		mcpToken := os.Getenv("MCP_AUTH_TOKEN")
		if err := guardPublicListen(*host, mcpToken); err != nil {
			log.Fatal(err)
		}
		addr := fmt.Sprintf("%s:%d", *host, *port)
		handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return mcpServer }, nil)
		srv := &http.Server{
			Addr:              addr,
			Handler:           requireBearer(mcpToken, handler),
			ReadHeaderTimeout: 10 * time.Second,
		}
		fmt.Fprintf(os.Stderr, "mcp-hetzner: streamable HTTP on http://%s\n", addr)
		if err := srv.ListenAndServe(); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("unknown transport %q", *transport)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
