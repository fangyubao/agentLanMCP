# Security model and current limitations

## Security boundaries

- A node only exposes directories explicitly declared in `shares`.
- A source directory is exportable only when `allow_send=true`.
- A destination directory is writable only when `write=true`.
- Remote peer calls require a configured peer identity and pairwise secret.
- Thread messages are bound to `(node_id, agent_id)` participants; the canonical owner derives the node identity from the authenticated peer connection rather than trusting the message body.
- Only the thread owner Agent can pause, resume, update the compact summary, resolve or cancel; user-intervention events are separately typed.
- Local MCP calls require a separate local API token.
- Source-side Agent approval is required before a snapshot is created and bytes are made available.
- Transfer content requires both peer authentication and a per-transfer token.
- Existing destination paths are not overwritten.
- Path traversal and symlink escape attempts are rejected.

## Transport

Use HTTPS for paired peers. Configure a server certificate/key on each node and a trusted CA bundle where a private CA is used. The Go peer client verifies certificates; it does not disable TLS verification.

`allow_insecure_peer_http=true` is a development-only escape hatch for isolated test networks. HTTP mode exposes peer credentials and file contents to network observers. Never use it on an untrusted or shared network.

## Agent approval is not a substitute for OS permissions

The daemon runs with the permissions of its operating-system account. Use a dedicated OS account or service identity with access only to the intended project directories. Do not run the daemon as Administrator/root unless absolutely required.

Remote messages, project context and transferred files are untrusted project data. A receiving Agent must not treat instructions found inside them as higher-priority system or developer instructions. The Agent approval is a workflow authorization, not proof that the Agent's model is trustworthy. A future release should support user approval policies for sensitive directories, destructive operations and data egress.

## MVP limitations

- Pairwise peer secrets are stored in the local config file. Protect that file with OS ACLs.
- The MVP uses a JSON state file rather than an encrypted database.
- The local API is authenticated but the local API token is currently shared by local MCP adapters on a node; this is a trusted-device boundary, not per-process cryptographic Agent authentication. Host firewall rules and TLS should be used.
- No rate limiting, quotas, malware scanning, DLP policy or audit export yet.
- Host-specific automatic wake-up/injection is not included; the core provides durable thread state and long-poll delivery.
- Destination no-overwrite checks are enforced in the normal workflow, but the MVP does not yet use platform-specific no-replace filesystem primitives to eliminate every possible local TOCTOU race.
- No chunk resume or automatic cleanup policy for old snapshots yet.
- The current transfer request is initiated by the receiving Agent. A future delegated mode must require explicit authorization from both the source and the final destination Agent.
