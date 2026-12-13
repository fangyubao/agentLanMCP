import { readFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";

interface MeshConfig {
  local_api_token?: string;
}

function defaultConfigPath(): string {
  if (process.env.MESH_CONFIG) return process.env.MESH_CONFIG;
  if (process.env.APPDATA) return join(process.env.APPDATA, "LANAgentMesh", "config.json");
  return join(homedir(), ".config", "lan-agent-mesh", "config.json");
}

function loadToken(): string {
  const fromEnv = process.env.MESH_LOCAL_TOKEN;
  if (fromEnv) return fromEnv;
  try {
    const cfg = JSON.parse(readFileSync(defaultConfigPath(), "utf8")) as MeshConfig;
    if (cfg.local_api_token) return cfg.local_api_token;
  } catch {
    // The error below provides a clearer setup instruction.
  }
  throw new Error("MESH_LOCAL_TOKEN is not set and local_api_token was not found in the Mesh config file");
}

export const daemonURL = (process.env.MESH_DAEMON_URL ?? "http://127.0.0.1:47831").replace(/\/$/, "");
const localToken = loadToken();

export async function api<T = unknown>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set("Authorization", `Bearer ${localToken}`);
  if (init.body && !headers.has("Content-Type")) headers.set("Content-Type", "application/json");
  const response = await fetch(`${daemonURL}${path}`, { ...init, headers });
  const raw = await response.text();
  let parsed: unknown = undefined;
  if (raw) {
    try { parsed = JSON.parse(raw); } catch { parsed = raw; }
  }
  if (!response.ok) {
    const detail = typeof parsed === "object" && parsed !== null ? JSON.stringify(parsed) : String(parsed ?? response.statusText);
    throw new Error(`Mesh daemon ${response.status}: ${detail}`);
  }
  return parsed as T;
}

export function jsonBody(value: unknown): string {
  return JSON.stringify(value);
}
