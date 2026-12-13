#!/usr/bin/env node
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { z } from "zod";
import { api, jsonBody } from "./client.js";

const server = new McpServer({
  name: "lan-agent-mesh",
  version: "0.2.0-beta.1",
});

function result(value: unknown) {
  return { content: [{ type: "text" as const, text: JSON.stringify(value, null, 2) }] };
}

function failure(error: unknown) {
  return {
    isError: true,
    content: [{ type: "text" as const, text: error instanceof Error ? error.message : String(error) }],
  };
}

async function run<T>(fn: () => Promise<T>) {
  try { return result(await fn()); } catch (error) { return failure(error); }
}

server.tool("mesh.node.info", "Get this device's LAN Agent Mesh node identity and endpoint.", {}, async () =>
  run(() => api("/v1/node")));

server.tool("mesh.peers.list", "List manually paired LAN Mesh peer nodes. Peer secrets are never returned.", {}, async () =>
  run(() => api("/v1/peers")));

server.tool("mesh.agent.heartbeat", "Register or refresh this Agent's presence on the local Mesh node.", {
  id: z.string().min(1),
  name: z.string().min(1),
  project_id: z.string().optional(),
  runtime: z.string().optional(),
  capabilities: z.array(z.string()).optional(),
}, async (args) => run(() => api("/v1/agents/heartbeat", {
  method: "POST", body: jsonBody(args),
})));

server.tool("mesh.agents.list", "List Agents currently registered on this Mesh node.", {}, async () =>
  run(() => api("/v1/agents")));

server.tool("mesh.agents.discover", "Discover Agents on paired peer nodes. This queries configured peers; automatic mDNS discovery is not in the MVP.", {
  peer_id: z.string().optional(),
}, async (args) => {
  const q = new URLSearchParams();
  if (args.peer_id) q.set("peer_id", args.peer_id);
  return run(() => api(`/v1/agents/discover${q.size ? `?${q.toString()}` : ""}`));
});

server.tool("mesh.context.publish", "Publish an explicit project context record (summary, decision, task, constraint or note) locally and optionally to paired peers. This is structured Agent-authored context, not hidden model reasoning.", {
  peer_ids: z.array(z.string()).optional(),
  project_id: z.string().min(1),
  agent_id: z.string().min(1),
  kind: z.enum(["summary", "decision", "task", "constraint", "note", "conversation_excerpt"]),
  title: z.string().optional(),
  content: z.string().min(1),
  tags: z.array(z.string()).optional(),
}, async (args) => run(() => api("/v1/context/publish", {
  method: "POST", body: jsonBody(args),
})));

server.tool("mesh.context.search", "Search local project context and, when peer_ids are provided, query selected paired peers for relevant summaries, decisions, tasks and notes.", {
  project_id: z.string().optional(),
  query: z.string().optional(),
  peer_ids: z.array(z.string()).optional(),
  limit: z.number().int().min(1).max(500).optional(),
}, async (args) => {
  const q = new URLSearchParams();
  if (args.project_id) q.set("project_id", args.project_id);
  if (args.query) q.set("q", args.query);
  if (args.peer_ids?.length) q.set("peer_ids", args.peer_ids.join(","));
  if (args.limit) q.set("limit", String(args.limit));
  return run(() => api(`/v1/context/search?${q.toString()}`));
});

server.tool("mesh.message.send", "Send a structured message to an Agent on a paired peer node. The message is queued; the receiving Agent reads it from mesh.message.inbox.", {
  peer_id: z.string().min(1),
  from_agent_id: z.string().min(1),
  to_agent_id: z.string().optional(),
  project_id: z.string().optional(),
  type: z.string().default("chat"),
  body: z.string().min(1),
}, async (args) => {
  const { peer_id, ...payload } = args;
  return run(() => api(`/v1/messages/send`, { method: "POST", body: jsonBody({ peer_id, ...payload }) }));
});

server.tool("mesh.message.broadcast", "Broadcast a structured message to multiple paired peer nodes. Each peer stores the message in its local Agent inbox.", {
  peer_ids: z.array(z.string().min(1)).min(1),
  from_agent_id: z.string().min(1),
  to_agent_id: z.string().optional(),
  project_id: z.string().optional(),
  type: z.string().default("chat"),
  body: z.string().min(1),
}, async (args) => run(() => api("/v1/messages/broadcast", {
  method: "POST", body: jsonBody(args),
})));

server.tool("mesh.message.inbox", "Read queued messages addressed to an Agent. Poll this tool to receive cross-device messages in the MVP; acknowledge each handled message with mesh.message.ack.", {
  agent_id: z.string().min(1),
  limit: z.number().int().min(1).max(500).optional(),
}, async (args) => {
  const q = new URLSearchParams({ agent_id: args.agent_id });
  if (args.limit) q.set("limit", String(args.limit));
  return run(() => api(`/v1/messages/inbox?${q.toString()}`));
});

server.tool("mesh.message.ack", "Acknowledge a message after the Agent has handled it so it is not returned again to that Agent.", {
  message_id: z.string().min(1),
  agent_id: z.string().min(1),
}, async (args) => run(() => api(`/v1/messages/${encodeURIComponent(args.message_id)}/ack`, {
  method: "POST", body: jsonBody({ agent_id: args.agent_id }),
})));

// Persistent multi-turn conversations. The daemon stores the canonical transcript;
// Agents fetch only unacknowledged messages and explicitly ACK after processing.
server.tool("mesh.chat.start", "Start a persistent multi-Agent conversation. The owner Agent should keep asking follow-up questions until the goal is solved or the user intervenes; do not stop after one reply.", {
  owner_agent_id: z.string().min(1),
  project_id: z.string().optional(),
  goal: z.string().min(1).max(8192),
  summary: z.string().max(16384).optional(),
  participants: z.array(z.object({
    node_id: z.string().min(1),
    agent_id: z.string().min(1),
    name: z.string().optional(),
    runtime: z.string().optional(),
    role: z.string().optional(),
  })).optional(),
}, async (args) => run(() => api("/v1/threads/start", { method: "POST", body: jsonBody(args) })));

server.tool("mesh.chat.list", "List persistent conversation threads visible to an Agent on this node.", {
  agent_id: z.string().min(1),
}, async (args) => {
  const q = new URLSearchParams({ agent_id: args.agent_id });
  return run(() => api(`/v1/threads?${q.toString()}`));
});

server.tool("mesh.chat.status", "Get the latest status and compact metadata for a persistent conversation thread.", {
  thread_id: z.string().min(1),
  agent_id: z.string().min(1),
}, async (args) => {
  const q = new URLSearchParams({ agent_id: args.agent_id });
  return run(() => api(`/v1/threads/${encodeURIComponent(args.thread_id)}?${q.toString()}`));
});

server.tool("mesh.chat.next", "Fetch new messages for this Agent in a persistent conversation. Use wait_ms to long-poll instead of repeatedly polling. After reading and processing messages, call mesh.chat.ack. The owner Agent should evaluate each reply and either ask a concise follow-up with mesh.chat.send or resolve the thread; continue until solved or user intervention.", {
  thread_id: z.string().min(1),
  agent_id: z.string().min(1),
  limit: z.number().int().min(1).max(200).optional(),
  wait_ms: z.number().int().min(0).max(25000).optional(),
}, async (args) => {
  const q = new URLSearchParams({ agent_id: args.agent_id });
  if (args.limit) q.set("limit", String(args.limit));
  if (args.wait_ms) q.set("wait_ms", String(args.wait_ms));
  return run(() => api(`/v1/threads/${encodeURIComponent(args.thread_id)}/next?${q.toString()}`));
});

server.tool("mesh.chat.history", "Read a bounded segment of the full conversation transcript. Use only when the compact summary and incremental messages are insufficient; prefer after_sequence to avoid loading old turns repeatedly.", {
  thread_id: z.string().min(1),
  agent_id: z.string().min(1),
  after_sequence: z.number().int().min(0).optional(),
  limit: z.number().int().min(1).max(1000).optional(),
}, async (args) => {
  const q = new URLSearchParams({ agent_id: args.agent_id });
  if (args.after_sequence !== undefined) q.set("after_sequence", String(args.after_sequence));
  if (args.limit) q.set("limit", String(args.limit));
  return run(() => api(`/v1/threads/${encodeURIComponent(args.thread_id)}/history?${q.toString()}`));
});

server.tool("mesh.chat.send", "Append a message or follow-up to an existing persistent conversation. Messages are stored durably and delivered to all participants through their local Mesh nodes.", {
  thread_id: z.string().min(1),
  from_agent_id: z.string().min(1),
  body: z.string().min(1).max(65536),
  kind: z.enum(["message", "user_intervention", "summary"]).optional(),
}, async (args) => run(() => api(`/v1/threads/${encodeURIComponent(args.thread_id)}/messages`, {
  method: "POST", body: jsonBody(args),
})));

server.tool("mesh.chat.ack", "Acknowledge the highest sequence returned by mesh.chat.next after the Agent has processed those messages. Do not ACK before processing.", {
  thread_id: z.string().min(1),
  agent_id: z.string().min(1),
  sequence: z.number().int().min(0),
}, async (args) => run(() => api(`/v1/threads/${encodeURIComponent(args.thread_id)}/ack`, {
  method: "POST", body: jsonBody({ agent_id: args.agent_id, sequence: args.sequence }),
})));

server.tool("mesh.chat.control", "Control a persistent conversation. Owner Agent can pause, resume, resolve, cancel or update the compact summary. Any participant can post a user intervention. Resolve only after the goal is genuinely satisfied.", {
  thread_id: z.string().min(1),
  agent_id: z.string().min(1),
  action: z.enum(["pause", "resume", "resolve", "cancel", "intervene", "summarize"]),
  body: z.string().max(65536).optional(),
  summary: z.string().max(16384).optional(),
}, async (args) => run(() => api(`/v1/threads/${encodeURIComponent(args.thread_id)}/control`, {
  method: "POST", body: jsonBody(args),
})));

server.tool("mesh.chat.invite", "Invite another Agent into an active persistent conversation. Default history mode is summary when a compact summary exists, otherwise full transcript. The owner controls invitations.", {
  thread_id: z.string().min(1),
  owner_agent_id: z.string().min(1),
  participant: z.object({
    node_id: z.string().min(1),
    agent_id: z.string().min(1),
    name: z.string().optional(),
    runtime: z.string().optional(),
    role: z.string().optional(),
  }),
  history_mode: z.enum(["summary", "full"]).optional(),
  summary: z.string().max(16384).optional(),
}, async (args) => run(() => api(`/v1/threads/${encodeURIComponent(args.thread_id)}/invite`, {
  method: "POST", body: jsonBody(args),
})));

server.tool("mesh.fs.shares", "List local shared-directory aliases and their read/write/export permissions. Physical paths are not exposed.", {}, async () =>
  run(() => api("/v1/fs/shares")));

server.tool("mesh.fs.list", "List entries in a locally shared directory. Remote directory access must use an Agent-approved transfer request.", {
  share: z.string().min(1),
  path: z.string().default(""),
}, async (args) => {
  const q = new URLSearchParams({ share: args.share, path: args.path });
  return run(() => api(`/v1/fs/list?${q.toString()}`));
});

server.tool("mesh.fs.read", "Read a small local shared text file (maximum 1 MiB). Use an approved transfer for larger or remote files.", {
  share: z.string().min(1),
  path: z.string().min(1),
}, async (args) => {
  const q = new URLSearchParams({ share: args.share, path: args.path });
  return run(() => api(`/v1/fs/read?${q.toString()}`));
});

server.tool("mesh.transfer.request", "Request a file or directory from a paired peer as part of a persistent conversation. The requester and source Agent must both be participants in the supplied thread, and the source Agent must explicitly approve before any bytes are transferred. Destination must be a writable local share and must not already exist.", {
  peer_id: z.string().min(1),
  thread_id: z.string().min(1),
  requester_agent_id: z.string().min(1),
  target_agent_id: z.string().min(1),
  source_share: z.string().min(1),
  source_path: z.string().min(1),
  destination_share: z.string().min(1),
  destination_path: z.string().min(1),
  purpose: z.string().min(1),
}, async (args) => {
  const { peer_id, ...payload } = args;
  return run(() => api(`/v1/transfers/request?peer_id=${encodeURIComponent(peer_id)}`, {
    method: "POST", body: jsonBody(payload),
  }));
});

server.tool("mesh.transfer.inbox", "List inbound file-transfer requests awaiting this node's designated source Agent approval.", {
  agent_id: z.string().min(1),
}, async (args) => {
  const q = new URLSearchParams();
  if (args.agent_id) q.set("agent_id", args.agent_id);
  return run(() => api(`/v1/transfers/inbox${q.size ? `?${q.toString()}` : ""}`));
});

server.tool("mesh.transfer.approve", "Approve an inbound transfer as the designated source Agent in the associated active Thread. The daemon snapshots the selected file/directory; only that immutable snapshot can be downloaded.", {
  transfer_id: z.string().min(1),
  agent_id: z.string().min(1),
}, async (args) => run(() => api(`/v1/transfers/${encodeURIComponent(args.transfer_id)}/decision`, {
  method: "POST", body: jsonBody({ decision: "approve", agent_id: args.agent_id }),
})));

server.tool("mesh.transfer.deny", "Deny an inbound transfer request as the designated source Agent.", {
  transfer_id: z.string().min(1),
  agent_id: z.string().min(1),
  reason: z.string().optional(),
}, async (args) => run(() => api(`/v1/transfers/${encodeURIComponent(args.transfer_id)}/decision`, {
  method: "POST", body: jsonBody({ decision: "deny", agent_id: args.agent_id, reason: args.reason }),
})));

server.tool("mesh.transfer.status", "Check whether the remote source Agent approved or denied an outbound transfer request.", {
  transfer_id: z.string().min(1),
}, async (args) => run(() => api(`/v1/transfers/${encodeURIComponent(args.transfer_id)}/status`)));

server.tool("mesh.transfer.download", "Download an approved immutable snapshot directly from the peer into the configured local destination share. The daemon verifies SHA-256 and refuses to overwrite existing paths.", {
  transfer_id: z.string().min(1),
}, async (args) => run(() => api(`/v1/transfers/${encodeURIComponent(args.transfer_id)}/download`, {
  method: "POST", body: "{}",
})));

const transport = new StdioServerTransport();
await server.connect(transport);
