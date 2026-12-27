# Hetzner MCP

Unofficial, not affiliated with Hetzner. This MIT-licensed MCP server gives a
client access to one project's Cloud resources, Storage Boxes and inference
configuration. It runs locally over stdio by default.

**Start with `--read-only` and a read-only project token.** Ask your client
to run `describe_project`, then `list_storage_boxes` or `list_inference_models`.
Use `get_server` to check a specific name and ID.

## Install

Download the archive for your OS and CPU from
[Releases](https://github.com/kivox/hetzner-mcp/releases), verify its SHA-256
against SHA256SUMS, extract it and put `mcp-hetzner` (Windows, `mcp-hetzner.exe`)
on PATH. Choose darwin for macOS and arm64 for Apple silicon.

Or use Go 1.25 or later with the module's current development branch:

```sh
go install github.com/kivox/hetzner-mcp/cmd/mcp-hetzner@develop
mcp-hetzner --version
```

Provide HCLOUD_TOKEN through the server's environment using your secret
manager. Alternatively, use the active hcloud CLI context in
`~/.config/hcloud/cli.toml`. HCLOUD_CONTEXT selects a different context and
HCLOUD_CONFIG selects a different file. Never paste credentials into chat.
Restart the server after changing credentials.

## Connect a client

Choose one setup. Use the full executable path if your client cannot find it.
GUI clients may need the hcloud context because they start outside your shell.

**Claude Code** with HCLOUD_TOKEN in the environment, install the read-only
plugin and its safe-server skill after installing the binary:

```text
/plugin install hetzner-mcp --marketplace kivox/hetzner-mcp
```

For a direct connection without the plugin:

```sh
claude mcp add --transport stdio hetzner -- mcp-hetzner --read-only
```

**Codex** can use the hcloud context. For environment authentication, use
this entry in `~/.codex/config.toml` to forward the variable explicitly.

```toml
[mcp_servers.hetzner]
command = "mcp-hetzner"
args = ["--read-only"]
env_vars = ["HCLOUD_TOKEN"]
```

**Claude Desktop, Gemini CLI, Cursor and pi** use the following JSON.
Merge the entry into any existing `mcpServers` object and restart the client.

```json
{
  "mcpServers": {
    "hetzner": {
      "command": "mcp-hetzner",
      "args": ["--read-only"]
    }
  }
}
```

| Client | Where to put it |
| --- | --- |
| Claude Desktop | Settings → Developer → Edit Config (`claude_desktop_config.json`) |
| Gemini CLI | `~/.gemini/settings.json` |
| Cursor | `~/.cursor/mcp.json` |
| pi | Install [the MCP adapter](https://pi.dev/packages/%40piarium/pi-mcp-adapter) with `pi install npm:@piarium/pi-mcp-adapter`, then use `~/.pi/agent/mcp.json` |

## Access and limits

- `--read-only` or `MCP_READ_ONLY=true` omits all changes, including
  `cloud_api`. With neither option the binary registers write tools too.
  Use a separate trusted session for changes and check the target first.
- `find_operations` searches both API specs offline. Fill in the path IDs
  and use `cloud_get` for GET. In write mode `cloud_api` supports POST, PUT
  and DELETE. Destructive calls need `confirm_name`, as the dedicated
  tools do. See the [security guide](docs/security.md).
- Generic requests accept JSON bodies up to 256 KiB. Larger responses
  return a preview and an error. Follow pagination and heed rate limits.
  The catalogue covers published management operations, not inference chat
  or Storage Box file transfers. Access depends on project permissions.
- The server keeps the project token out of tool calls. Newly issued
  credentials can appear in results. Do not repeat or log them.
- For local HTTP use `mcp-hetzner --read-only --transport http` on
  `http://127.0.0.1:8080/`. Non-loopback binds require MCP_AUTH_TOKEN.
  Read the [security guide](docs/security.md) before exposing a listener.

See the [tool reference](docs/tools.md), [change log](CHANGELOG.md),
[contributing guide](CONTRIBUTING.md) and [security reports](SECURITY.md).
