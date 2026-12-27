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

One rule covers destroying and overwriting. It applies to the typed delete
and rebuild tools and to cloud_api for every DELETE, server rebuild,
Storage Box snapshot rollback and server or Storage Box password reset.
confirm_name must equal the live name of the target (for an unnamed image
its description, or its id if both are empty), and delete protection, or
rebuild protection for a rebuild, must be off. The server reads the target
first. The rule does not cover other changes, such as replacing firewall
rules, importing a zone file or removing a load balancer service.

Read-only mode omits changing tools. Discovery still describes the full
catalogue. Tool annotations are hints to clients. A confirm_name only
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
