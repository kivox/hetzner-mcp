# MCP tools

Generated with `go test ./internal/server -run TestToolReference -update-tools`.
Only tools marked read-only are registered with `--read-only`. Write tools (not read-only) register only with the explicit `--allow-writes` opt-in; `--read-only` always wins over it. Idempotence describes the intended effect of repeating identical arguments.

| Tool | Read-only | Destructive | Idempotent | Purpose |
| --- | --- | --- | --- | --- |
| `apply_firewall` | false | true | true | Apply or remove a firewall on a server or a label selector. Set remove to true to detach it. |
| `cloud_api` | false | true | false | POST, PUT, or DELETE one API path from find_operations. The server authenticates and performs the request. Use cloud_get for GET. Calls that destroy data or reset a password also need confirm_name equal to the live name of the target, with its protection off: every DELETE, rebuild, disable_backup (deletes all existing backups), snapshot rollback and snapshot plan, password resets, firewall set_rules, load balancer delete_service, zone file import, and record set set_records and remove_records. Never include a token or hostname. |
| `cloud_get` | true | false | true | GET one API path from find_operations. The server authenticates and performs the request. Read-only. Add query page and per_page when a list is incomplete. |
| `create_firewall` | false | false | false | Create a firewall and its rules. Apply it afterwards with apply_firewall. |
| `create_server` | false | false | false | Create a server. The server resolves type, image, location, and SSH keys, then sends the request. Waits by default. Returns a root password only when no SSH key was used. |
| `create_ssh_key` | false | false | false | Store an OpenSSH public key in the project. The server sends it to Hetzner. Do not send a private key. |
| `create_volume` | false | false | false | Create a volume. Size is in GB and can only grow later. The server sends the request and waits by default. |
| `delete_firewall` | false | true | true | Delete a firewall. confirm_name must match the firewall name. |
| `delete_server` | false | true | true | Delete a server. confirm_name must exactly match the live name from get_server. |
| `delete_ssh_key` | false | true | true | Delete an SSH key. confirm_name must match the key name. id may be omitted: the key is then found by confirm_name. |
| `describe_project` | true | false | true | Read this Cloud project in one call: the first page of servers plus totals for volumes, firewalls, networks, load balancers, SSH keys, and IPs. Start here. |
| `disable_server_rescue` | false | true | true | Turn rescue mode off. The server must be rebooted for the normal system to boot again. |
| `enable_server_rescue` | false | false | false | Turn rescue mode on for a server that is off. Omit ssh_keys to get a one-time root password. Reboot afterwards to boot into rescue. |
| `find_operations` | true | false | true | Search the Hetzner API catalog. Use this before cloud_api. An empty query returns tags. The server, not you, will perform the call. |
| `get_action` | true | false | true | Read one Hetzner action by id. Use this when a previous tool returned an action and wait was false. |
| `get_firewall` | true | false | true | Get one firewall by id or name, including rules. |
| `get_server` | true | false | true | Get one server by id or name, including public IPs and status. |
| `get_storage_box` | true | false | true | Read one Storage Box by numeric id. |
| `get_volume` | true | false | true | Get one volume by id or name, including its server and device. |
| `list_actions` | true | false | true | Read Hetzner actions by id. The project-wide list requires at least one id. For one server's history use list_server_actions. |
| `list_firewalls` | true | false | true | List firewalls and their rules. |
| `list_floating_ips` | true | false | true | List floating IPs and the server each is assigned to. |
| `list_images` | true | false | true | List images. Defaults to system images so the result stays small. Use the name as create_server.image. |
| `list_inference_models` | true | false | true | List inference models by page, optionally filtered by name. |
| `list_isos` | true | false | true | List bootable ISOs for attaching to a server. Use the name with server_iso attach. |
| `list_load_balancers` | true | false | true | List load balancers with public IPs and target counts. Change one with cloud_api. |
| `list_locations` | true | false | true | List datacenter locations. Use the name as create_server.location. |
| `list_networks` | true | false | true | List private networks with their IP range and how many servers are attached. Change a network with cloud_api. |
| `list_primary_ips` | true | false | true | List primary IPs and the resource each is assigned to. |
| `list_server_actions` | true | false | true | List the action history of one server, one page at a time. Filter by status and call again with next_page when it is set. |
| `list_server_types` | true | false | true | List server types with cores, memory, and disk. Use the name as create_server.server_type. |
| `list_servers` | true | false | true | List servers in this project, one page at a time. Call again with next_page when it is set. |
| `list_ssh_keys` | true | false | true | List SSH keys in the project. Pass a key name to create_server. |
| `list_storage_boxes` | true | false | true | List Storage Boxes by page, optionally filtered by label. |
| `list_volumes` | true | false | true | List volumes, including which server they are attached to. |
| `rebuild_server` | false | true | false | Reinstall a server from an image. This erases the disk. confirm_name must match the live name and rebuild protection must be off. |
| `request_console` | false | false | false | Open the noVNC console for a server. Returns a short-lived wss_url and password. Do not repeat or log them. |
| `server_backup` | false | true | true | Enable or disable automatic backups. Disabling deletes all existing backups of the server, so it needs confirm_name equal to the live name, with delete protection off. The server sends the action and waits by default. |
| `server_iso` | false | true | true | Attach or detach a bootable ISO. It is used on the next power cycle, so reboot afterwards. The server sends the action and waits by default. |
| `server_network` | false | true | true | Attach a server to a private network or detach it, with an optional private IP and alias IPs. The server sends the action and waits by default. |
| `server_power` | false | true | false | Change server power. Prefer shutdown. poweroff and reset are hard power cuts. The server sends the action and waits by default. |
| `set_firewall_rules` | false | true | true | Replace all rules on a firewall. The server sends the full rule list. An empty list clears the firewall. The old rules are lost, so confirm_name must match the firewall name. |
| `set_server_protection` | false | true | true | Turn delete or rebuild protection on or off. Disable delete protection before delete_server. The server sends the action and waits by default. |
| `update_firewall` | false | true | true | Rename a firewall or change its labels. Rules and attachments stay as they are; use set_firewall_rules and apply_firewall for those. |
| `update_server` | false | true | true | Rename a server, or change its labels. labels replaces the whole map, add_labels merges keys, remove_label_keys drops keys. Omitted fields stay as they are. |
| `update_ssh_key` | false | true | true | Rename an SSH key or change its labels. Key material cannot be changed; create a new key instead. |
| `update_volume` | false | true | true | Rename a volume or change its labels. Growing a volume belongs to volume_action resize. |
| `volume_action` | false | true | false | Attach, detach, resize, or delete a volume. Delete requires confirm_name. The server performs the action. |
