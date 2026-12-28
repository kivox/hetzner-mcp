# Security model

Each process resolves one project credential at startup. Every connected
client shares its privileges. Prefer stdio and a dedicated read-only project
token. An agent with shell or filesystem access could independently read its
environment or local CLI config. Isolate that access separately.

The server selects an HTTPS endpoint from the embedded catalogue. Cloud
uses api.hetzner.cloud and Storage Boxes and inference use api.hetzner.com.
The clients refuse redirects. Generic calls match a method and path template.
Supply query parameters separately. Hosts, headers, traversal and encoded
paths are invalid. A matching template does not validate the request body.

Path parameters must be numeric ids, except DNS zone and record set names
and record types, so a name cannot reshape a path.

One rule covers destroying data and resetting passwords. confirm_name must
equal the live name of the target (for an unnamed image its description, or
its id if both are empty), and delete protection, or rebuild protection for a
rebuild, must be off. Change protection on a record set blocks it too, and a
Storage Box's delete protection also covers its snapshots and subaccounts.
The server reads the target first. The rule applies to the typed delete and
rebuild tools, set_firewall_rules, server_backup disable, and to cloud_api
for every DELETE and these operations:

- `rebuild_server` erases the disk.
- `disable_server_backup` deletes all existing backups of the server.
- `rollback_storage_box_snapshot` removes newer data and snapshots.
- `enable_storage_box_snapshot_plan` can delete snapshots over its maximum.
- `reset_server_password`, `reset_storage_box_password` and
  `reset_storage_box_subaccount_password` lock out the old password.
- `set_firewall_rules` and `delete_load_balancer_service` discard settings
  that the request does not describe.
- `import_zone_zonefile`, `set_zone_rrset_records` and
  `remove_zone_rrset_records` discard DNS records.

The other changes are open: they need no confirm_name. Creating (every
`create_` operation) destroys nothing, and neither does editing names,
labels and similar settings (every PUT; note that `auto_delete` on an IP
makes a later server deletion remove the IP). The rest:

- Power: `poweron_server`, `shutdown_server` and `reboot_server` keep data.
  `poweroff_server` and `reset_server` cut power, so unsaved data in the
  running system can be lost. Nothing stored by Hetzner is removed.
- Reachability, which can lock users out until the inverse call is made:
  `apply_firewall_to_resources`, `remove_firewall_from_resources`,
  `add_load_balancer_target`, `remove_load_balancer_target`,
  `add_load_balancer_service`, `update_load_balancer_service`,
  `attach_load_balancer_to_network`, `detach_load_balancer_from_network`,
  `enable_load_balancer_public_interface`,
  `disable_load_balancer_public_interface`, `attach_server_to_network`,
  `detach_server_from_network`, `change_server_alias_ips`,
  `assign_floating_ip`, `unassign_floating_ip`, `assign_primary_ip`,
  `unassign_primary_ip`, `add_network_route`, `delete_network_route`,
  `add_network_subnet`, `delete_network_subnet` (Hetzner refuses a subnet in
  use), `change_network_ip_range`.
- Storage Box access, with no files removed:
  `update_storage_box_access_settings`,
  `update_storage_box_subaccount_access_settings`,
  `change_storage_box_subaccount_home_directory`.
- Devices and boot, with no disk written: `attach_volume`, `detach_volume`,
  `attach_server_iso`, `detach_server_iso`, `enable_server_rescue`,
  `disable_server_rescue`, `request_server_console`,
  `add_server_to_placement_group`, `remove_server_from_placement_group`.
- Plans and sizes, with no data removed: `change_server_type` and
  `resize_volume` (disks never shrink), `change_storage_box_type`,
  `change_load_balancer_type`, `change_load_balancer_algorithm`,
  `enable_server_backup`, `disable_storage_box_snapshot_plan` (keeps the
  snapshots), `retry_certificate`.
- DNS and pointers, set back by repeating the call with the old value:
  `add_zone_rrset_records`, `update_zone_rrset_records` (comments only),
  `change_zone_ttl`, `change_zone_rrset_ttl`,
  `change_zone_primary_nameservers`, `change_server_dns_ptr`,
  `change_floating_ip_dns_ptr`, `change_primary_ip_dns_ptr`,
  `change_load_balancer_dns_ptr`.
- Protection itself, since this is how it is lifted before a guarded call:
  `change_server_protection`, `change_volume_protection`,
  `change_image_protection`, `change_network_protection`,
  `change_load_balancer_protection`, `change_floating_ip_protection`,
  `change_primary_ip_protection`, `change_zone_protection`,
  `change_zone_rrset_protection`, `change_storage_box_protection`.

Read-only mode omits changing tools. Since 0.4.1 changing tools register
only with the explicit `--allow-writes` (or `MCP_ALLOW_WRITES=true`)
opt-in, and `--read-only` always wins over it. Discovery still describes
the full catalogue. Tool annotations are hints to clients. A confirm_name only
proves that the caller read the name. Ask before deletion and keep
protection enabled. Treat remote labels, names and other resource data as
untrusted input.

When a wait fails, times out or is cancelled, the result is marked as an
error and keeps the new ids and any one-time password. A client that itself
cancels or times out a call may discard that reply. Then read the resource,
and reset the password if you need one.

Tool results may include sensitive project data. A warning accompanies
new passwords, console credentials and inference tokens. The client still
receives these values. Disable transcript storage or use Hetzner directly
for credential creation. Revoke exposed tokens, rotate passwords and
review project actions after a leak.

HTTP listens on MCP_HOST and MCP_PORT (defaults 127.0.0.1 and 8080).
Set MCP_AUTH_TOKEN to a separate random value and send it as a bearer
credential on every request. Without it, any local process that can
connect to the loopback listener may use the tools. Use TLS termination
and network access controls for remote connections. The listener itself
speaks plain HTTP. Keep request and response bodies out of proxy logs.
