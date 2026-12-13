# agentLanMCP

LAN Agent Mesh MCP — a local-network collaboration layer for independent Agents.

**Target source version:** 0.2.0-beta.1  
**Repository status:** bootstrap initialized; complete source import is pending.

## Publish the complete source tree

The complete project bundle is available as the ChatGPT delivery artifact `lan-agent-mesh-0.2.0-beta.1.zip`. After downloading it, clone this repository and run the helper:

```powershell
git clone https://github.com/fangyubao/agentLanMCP.git
cd agentLanMCP
powershell -ExecutionPolicy Bypass -File .\scripts\push-source.ps1 -SourceZip "C:\path\lan-agent-mesh-0.2.0-beta.1.zip" -RepoDir .
```

The helper copies the project tree, stages the source, commits it and pushes to `main`. Generated `dist/` output is excluded by the project's `.gitignore`.

## Project design

- Persistent multi-turn Agent-to-Agent conversation threads.
- Multi-Agent participation and late invitations.
- Pause, resume, user intervention, resolve and cancel controls.
- Incremental context delivery to limit token overhead.
- Agent-approved remote file transfer.
- Immutable source snapshots and SHA-256 verification.
- Peer-to-peer LAN data transfer; file bytes do not pass through model context.

## Verification boundary

The 0.2.0-beta.1 build has passed Go tests, race detection, vet, repeated server integration tests, three-process loopback conversation tests, and Windows/Linux cross-compilation.

It has not yet completed physical multi-device LAN acceptance, official MCP SDK runtime handshake verification, or host-specific Claude Code/Codex/Pi session wake-up adapters. See the source bundle's `docs/DELIVERY_TESTS.md` and `docs/DELIVERY_REPORT_0.2.0-beta.1.md`.

## Security

Do not expose the daemon to untrusted networks. Use TLS, strong peer credentials, host firewall rules and explicit shared-directory allow-lists. Development HTTP examples are for isolated test networks only.

## License

MIT.