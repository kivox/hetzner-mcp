# Changelog

## 0.4.0 - 2026-12-27

- Moved the Go module to github.com/kivox/hetzner-mcp.
- Added Storage Box and inference discovery, queries and changes through
  the second Hetzner API, plus dedicated inventory tools.
- Added read-only registration, credential warnings and a Claude Code plugin.
- Added generated tool documentation, weekly API comparison and tagged builds.
- Destructive cloud_api calls now require confirm_name and check protection.
- A failed, slow or cancelled wait returns the new ids and one-time password.
- Path ids must match their kind, delete_ssh_key works with a name alone,
  generic responses are bounded while read, a dropped connection no longer
  crashes the server, and the undocumented sse transport alias is gone.
