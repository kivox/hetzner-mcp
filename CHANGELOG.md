# Changelog

## 0.4.1 - unreleased

- **Breaking:** changing tools (including `cloud_api`) now register only
  with the explicit `--allow-writes` or `MCP_ALLOW_WRITES=true`; without
  the opt-in the server exposes no changes. `--read-only` always wins
  over `--allow-writes`. Read tools register as before.
- `cloud_api` refuses with an actionable error when writes are disabled.
- The gate runs the tests under the race detector.

## 0.4.0 - 2026-12-27

- Moved the Go module to github.com/kivox/hetzner-mcp.
- Added Storage Box and inference discovery, queries and changes through
  the second Hetzner API, plus dedicated inventory tools.
- Added read-only registration, credential warnings and a Claude Code plugin.
- Added generated tool documentation, weekly API comparison and tagged builds.
- Calls that destroy data or reset a password require confirm_name and check
  protection, in cloud_api and the typed tools. This includes disabling
  backups (which deletes them), firewall rule replacement, zone file import
  and record set overwrites. set_firewall_rules and server_backup disable
  now need confirm_name.
- An oversized reply to a write keeps its credentials and ids.
- A failed, slow or cancelled wait returns the new ids and one-time password.
- Path ids must match their kind, delete_ssh_key works with a name alone,
  generic responses are bounded while read, a dropped connection no longer
  crashes the server, and the undocumented sse transport alias is gone.
