# LAN Agent Mesh MCP

**Universal cross-device Agent collaboration over a local network.**

LAN Agent Mesh gives independent Agents on different computers a shared collaboration layer for messages, project context and Agent-approved data exchange. It is exposed to Agent runtimes through MCP, while a local Go daemon handles networking and file I/O outside the model context.

> Status: **0.2.0-beta.1 — persistent conversation threads and multi-node loop tested; not yet production-hardened.**

## Design rule

**Chat controls data; the data plane moves bytes.**

A requesting Agent creates a transfer request through MCP, linked to the active conversation `thread_id` and a designated source `target_agent_id`. Both Agents must be participants in that thread. The source-side Agent explicitly approves or denies it. On approval, the source daemon creates an immutable snapshot and issues a per-transfer, peer-bound authorization token that expires after 30 minutes. The destination daemon then pulls the snapshot directly over the LAN, verifies SHA-256, and commits it to an explicitly configured destination share. File contents never pass through an LLM context.

## Architecture

```mermaid
flowchart TB
  subgraph Runtime[Agent runtime]
    A1[Claude Code]
    A2[Codex]
    A3[Pi / other MCP host]
  end
  MCP[MCP adapter - TypeScript]
  D[Mesh Daemon - Go]
  C[Control API / message inbox / authorization]
  F[File snapshot and transfer engine]
  P2P[Peer-to-peer LAN transport]
  PEER[Other device Mesh Daemon]
  subgraph Other[Other device]
    PEER
    PA[Source Agent approves request]
  end
  A1 --> MCP
  A2 --> MCP
  A3 --> MCP
  MCP --> D
  D --> C
  D --> F
  C <--> P2P
  F <--> P2P
  P2P <--> PEER
  PEER --> PA
```

Each device runs one daemon. Each Agent connects to its local daemon using an MCP adapter. Nodes communicate directly with paired peers. No central server is required for the current two-node workflow.

## What is implemented in 0.2.0-beta.1

- Go daemon with a local authenticated HTTP API.
- TypeScript MCP adapter using the official MCP SDK.
- Agent heartbeat/registration, local listing and discovery across paired peers.
- Peer-to-peer structured messages with an inbox and per-Agent acknowledgements.
- Persistent multi-turn conversation threads with a canonical owner transcript and global sequence.
- Multi-node thread participants, late invitations, per-Agent delivery cursors and idempotent message IDs.
- Long-poll `next` delivery (up to 25 seconds), pause/resume/resolve/cancel/summarize and user-intervention events.
- Thread routing through participant nodes to the canonical owner, with peer-node + Agent participant binding checks.
- Explicit project context publishing and keyword search across selected paired peers.
- File or directory transfer requests linked to an active conversation Thread; both requester and source Agent must be thread participants.
- Source-side Agent approval or denial before bytes are sent.
- Immutable source snapshot created at approval time.
- Direct peer-to-peer HTTP streaming over TCP (not through the model).
- SHA-256 and size verification before destination commit.
- Destination share allow-list and path traversal/symlink checks.
- Refusal to overwrite an existing destination.
- Optional TLS server certificate and trusted CA configuration.

## Not implemented yet

These are intentionally not represented as completed features:

- mDNS/DNS-SD automatic discovery; 0.1.0 uses explicit peer pairing in config.
- Full A2A protocol compatibility; 0.1.0 uses a small structured message envelope over the Mesh peer API.
- QUIC transport; 0.1.0 uses HTTP streaming over TCP.
- Chunk-level resume, parallel chunk transfer, content-addressed deduplication and compression tuning.
- SQLite persistence; 0.1.0 uses an atomic local JSON state file. SQLite is planned before a production/GA release.
- Continuous bidirectional directory sync and file watchers.
- Automatic extraction of a host Agent's entire conversation history; Agents must explicitly publish useful context records.
- Host-specific Runtime Adapters that automatically wake or inject messages into Claude Code, Codex, Pi or a closed session. The core provides durable threads and long-poll delivery; a participating runtime must call `mesh.chat.next` or use a host-specific adapter.
- OS-level virtual filesystem mounts (WinFsp/FUSE).
- Multi-hop routing and delegated three-party transfers.

## Repository layout

```text
lan-agent-mesh/
├── daemon/                 # Go Mesh Daemon
│   ├── cmd/mesh-daemon/
│   └── internal/
│       ├── config/         # Node, peer and share configuration
│       ├── model/           # Agent/message/transfer models
│       ├── server/          # Local and peer HTTP APIs
│       ├── store/           # Local persistent state
│       └── transfer/        # Path safety, snapshots and extraction
├── mcp/                    # TypeScript MCP adapter
├── docs/                   # Architecture, protocol and security notes
├── examples/               # Example node configuration
└── scripts/                # Build and three-node smoke-test helpers
```

## Build the daemon

Requires Go 1.23 or newer.

```powershell
cd daemon
go test ./...
go build -o ..\dist\mesh-daemon.exe .\cmd\mesh-daemon
```

Or on Linux/macOS:

```bash
cd daemon
go test ./...
go build -o ../dist/mesh-daemon ./cmd/mesh-daemon
```

Run the automated daemon checks and the three-process loopback test:

```bash
./scripts/verify.sh
python3 scripts/smoke-three-nodes.py
```

The three-node smoke test starts separate daemon processes, checks the persistent A↔B loop, invites C, exercises long-poll and user intervention, resolves the thread, restarts the owner daemon and verifies the transcript persists.

On first launch, the daemon creates a config file:

- Windows: `%APPDATA%\LANAgentMesh\config.json`
- Linux/macOS: `~/.config/lan-agent-mesh/config.json`

```powershell
.\mesh-daemon.exe
```

The first-run config has no shared folders or peers. Edit it before connecting another device.

## Configure two nodes

See the HTTPS examples [`examples/mesh.example.json`](examples/mesh.example.json) and [`examples/mesh-node-b.example.json`](examples/mesh-node-b.example.json). For an isolated test LAN only, use [`examples/mesh-node-a.dev.example.json`](examples/mesh-node-a.dev.example.json) and [`examples/mesh-node-b.dev.example.json`](examples/mesh-node-b.dev.example.json), which explicitly enable unencrypted HTTP. Each node needs:

- A unique `node_id`.
- `listen_addr` set to `0.0.0.0:47831` (or another LAN-reachable address).
- `advertise_url` set to the node's LAN address.
- A unique `local_api_token` (generated on first launch).
- A shared pairwise peer token configured on both nodes.
- Explicit `shares` with read/write/export permissions.

For example, node A exports a source folder:

```json
{
  "name": "backend",
  "path": "D:\\Projects\\backend",
  "read": true,
  "write": false,
  "allow_send": true
}
```

Node B accepts files into a destination folder:

```json
{
  "name": "integration",
  "path": "D:\\Projects\\integration",
  "read": true,
  "write": true,
  "allow_send": false
}
```

A's peer table must contain B's node ID, URL and pairwise token. B's peer table must contain A's node ID, URL and the **same pairwise token**. Use a cryptographically random secret of at least 24 characters (the helper `scripts/new-peer-token.ps1` prints one). Do not reuse the local MCP API token as a peer token.

### Transport security

For peer connections, use HTTPS with a certificate trusted by the other node. Configure `tls_cert_file`, `tls_key_file`, and, for a private LAN CA, `tls_ca_file`. The MCP adapter can trust a private CA through Node's `NODE_EXTRA_CA_CERTS` environment variable.

For an isolated development network only, set `allow_insecure_peer_http: true` on both nodes and use `http://` peer URLs. This sends traffic and peer bearer credentials without transport encryption. Do not use this setting on shared, public or untrusted networks.

The daemon's HTTP API is protected by `local_api_token`, but production deployments should still use TLS and host firewall rules. Keep the config and state directories private.

## Build the MCP adapter

Requires Node.js 20 or newer.

```powershell
cd mcp
npm install
npm run build
```

The archive includes pre-transpiled `mcp/dist` JavaScript. You still need to install the official runtime dependencies before launching it. In the build environment, npm registry access timed out, so the SDK-backed MCP runtime could not be launched here; see [`docs/DELIVERY_TESTS.md`](docs/DELIVERY_TESTS.md).

The adapter reads `local_api_token` from the daemon config, or from `MESH_LOCAL_TOKEN`. Set:

- `MESH_CONFIG`: path to the daemon config file (recommended).
- `MESH_DAEMON_URL`: local daemon URL, default `http://127.0.0.1:47831`.
- `NODE_EXTRA_CA_CERTS`: optional private CA bundle when using HTTPS with a private CA.

Example MCP server configuration (adapt the path to your machine):

```json
{
  "mcpServers": {
    "lan-agent-mesh": {
      "command": "node",
      "args": ["D:/Tools/lan-agent-mesh/mcp/dist/index.js"],
      "env": {
        "MESH_CONFIG": "C:/Users/you/AppData/Roaming/LANAgentMesh/config.json",
        "MESH_DAEMON_URL": "https://127.0.0.1:47831",
        "NODE_EXTRA_CA_CERTS": "C:/Tools/lan-agent-mesh/certs/lan-mesh-ca.crt"
      }
    }
  }
}
```

For local HTTP development, set `MESH_DAEMON_URL` to `http://127.0.0.1:47831` and omit the CA variable.

## First collaboration flow

Assume:

- Node A has a source share named `backend` and Agent ID `agent-backend`.
- Node B has a writable destination share named `integration` and Agent ID `agent-frontend`.
- B has A configured as a paired peer.

1. B calls `mesh.transfer.request` with the active `thread_id`, `peer_id`, `requester_agent_id`, designated `target_agent_id`, `source_share`, `source_path`, `destination_share`, `destination_path` and `purpose`.
2. A calls `mesh.transfer.inbox` to inspect pending requests.
3. A's Agent checks the request and calls `mesh.transfer.approve` (or `mesh.transfer.deny`).
4. A snapshots the requested file/directory at approval time. Later edits to the source do not change this approved snapshot.
5. B calls `mesh.transfer.status` and waits for `approved`.
6. B calls `mesh.transfer.download`. B pulls the snapshot directly from A, verifies its SHA-256 and writes it into the configured destination share.

The destination Agent's request inside the active Thread is its authorization to write into the destination share. A's explicit approval is required to export the source data. The daemon checks both participants against the Thread before accepting the request and checks again when the source Agent approves it. A future delegated-transfer mode will add a separate destination-side approval when a third Agent requests a transfer on behalf of another Agent.

## Persistent conversation loop (0.2.0)

A conversation is a durable Thread, not a one-shot message. The owner Agent starts a Thread with a goal and participants. Every participant receives the same `thread_id`; the owner daemon serializes messages and stores the canonical transcript. Participants fetch incremental messages with `mesh.chat.next`, acknowledge after processing, and send replies with `mesh.chat.send`. The owner Agent evaluates each reply and continues asking follow-up questions until the goal is satisfied, the user intervenes, or the Thread is paused/cancelled. There is no fixed turn-count limit.

The daemon stores full history; MCP responses contain only unacknowledged messages plus compact thread metadata. `mesh.chat.next` supports a 25-second long poll to avoid rapid polling. The owner can invite another Agent into an active Thread. Late participants can receive only the compact summary (skipping old turns) or explicitly request the full transcript. See [`docs/CONVERSATION_LOOP.md`](docs/CONVERSATION_LOOP.md) and [`examples/AGENT_MESH_PLAYBOOK.md`](examples/AGENT_MESH_PLAYBOOK.md).

**Runtime limitation:** MCP cannot force a host model to start a new turn or inject into a closed session. An Agent that is participating must remain in its orchestration loop and call `mesh.chat.next`; automatic wake-up of idle sessions requires a host-specific Runtime Adapter.

## MCP tools in 0.2.0

| Tool | Purpose |
|---|---|
| `mesh.node.info` | Local node identity |
| `mesh.peers.list` | Paired peers |
| `mesh.agent.heartbeat` | Register Agent presence |
| `mesh.agents.list` | Local Agents |
| `mesh.agents.discover` | Query Agents on paired peer nodes |
| `mesh.message.send` | Send a message to one peer |
| `mesh.message.broadcast` | Send a message to multiple paired peers |
| `mesh.message.inbox` | Poll queued messages |
| `mesh.message.ack` | Acknowledge handled messages |
| `mesh.chat.start` | Start a persistent multi-Agent conversation thread |
| `mesh.chat.list` | List active and historical threads visible to an Agent |
| `mesh.chat.status` | Read current thread status and compact metadata |
| `mesh.chat.next` | Fetch incremental messages or long-poll for up to 25 seconds |
| `mesh.chat.history` | Read a bounded full-transcript segment on demand |
| `mesh.chat.send` | Append a reply or follow-up to the same thread |
| `mesh.chat.ack` | Acknowledge processed messages using a sequence cursor |
| `mesh.chat.control` | Pause, resume, resolve, cancel, update summary or post user intervention |
| `mesh.chat.invite` | Add another Agent to an existing thread |
| `mesh.context.publish` | Publish explicit project summaries, decisions, tasks and notes to local/peer nodes |
| `mesh.context.search` | Search local context and selected peers |
| `mesh.fs.shares` | List local share aliases and permissions |
| `mesh.fs.list` | List a local shared directory |
| `mesh.fs.read` | Read a small local text file (max 1 MiB) |
| `mesh.transfer.request` | Request an approved remote file/directory transfer |
| `mesh.transfer.inbox` | Inspect inbound transfer requests |
| `mesh.transfer.approve` | Approve and snapshot a request |
| `mesh.transfer.deny` | Deny a request |
| `mesh.transfer.status` | Check outbound transfer state |
| `mesh.transfer.download` | Pull and verify an approved snapshot |

## Development checks

```bash
cd daemon
go test ./...
```

The integration tests exercise peer message delivery, persistent A↔B multi-turn conversations, long-poll delivery, A/B/C thread invitation, ACK cursors, pause/resume, user intervention, owner-only resolution, restart persistence, peer identity binding, source-side approval, file/directory transfer, SHA-256 verification and path containment.

## License

MIT. See [`LICENSE`](LICENSE).
