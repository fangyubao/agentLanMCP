# agentLanMCP

LAN Agent Mesh MCP — a local-network collaboration layer for independent Agents.

**Version:** 0.2.0-beta.1  
**Status:** Beta candidate; not production-hardened.

## Complete source

Download the complete source tree: [agentLanMCP-source-0.2.0-beta.1.tar.xz](./agentLanMCP-source-0.2.0-beta.1.tar.xz).

The archive contains the Go Mesh Daemon, TypeScript MCP adapter, persistent multi-agent conversation threads, tests, documentation, example configurations and build scripts. Generated binaries, build output, caches and local credentials are excluded.

Extract with:

```bash
tar -xJf agentLanMCP-source-0.2.0-beta.1.tar.xz
```

## Core design

- Persistent multi-turn Agent-to-Agent conversation threads.
- Multi-Agent participation and late invitations.
- Pause, resume, user intervention, resolve and cancel controls.
- Incremental context delivery to limit token overhead.
- Agent-approved remote file transfer.
- Immutable source snapshots and SHA-256 verification.
- Peer-to-peer LAN data transfer; file bytes do not pass through model context.

## Build

Requires Go 1.23+ and Node.js 20+.

```bash
cd daemon
go test ./...
go build -o ../dist/mesh-daemon ./cmd/mesh-daemon

cd ../mcp
npm install
npm run build
```

## Verification

The beta source includes `scripts/verify.sh` and `scripts/smoke-three-nodes.py` for Go checks and a three-process loopback conversation test.

The current beta has not yet completed physical multi-device LAN acceptance, official MCP SDK runtime handshake verification, or host-specific Claude Code/Codex/Pi session wake-up adapters. See `docs/DELIVERY_TESTS.md` and `docs/DELIVERY_REPORT_0.2.0-beta.1.md`.

## Security

Do not expose the daemon to untrusted networks. Use TLS, strong peer credentials, host firewall rules and explicit shared-directory allow-lists. Development HTTP examples are for isolated test networks only.

## License

MIT.