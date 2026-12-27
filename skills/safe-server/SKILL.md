---
name: safe-server
description: Inspect a Hetzner server and confirm the target before changes or deletion.
---

Start with describe_project and list_servers. Follow pagination. Use get_server
to check the exact name, ID, IP, status and protection. Name the server and ID
in your reply and explain the effect of any proposed change.

In read-only mode, stop after inspection. Before deletion, ask for explicit
confirmation of the named server and ID. Read it again and stop if it changed
or is protected. Use delete_server with the live confirm_name. Never guess
confirm_name for cloud_api: read the live name first. Never repeat passwords
or tokens.
