import { http } from '@/lib/http.ts';

export type MCPKey = {
  id: string;
  name: string;
  owner: string; // empty for the shared key of an earlier version
  createdAt: number; // seconds, 0 if not known
  expiresAt: number; // seconds, 0 for never
  expired: boolean;
  canRevoke: boolean;
};

export type MCPConfig = {
  enabled: boolean;
  keys: MCPKey[];
  transitioning: boolean;
};

export type MCPActivity = {
  time: number;
  count: number;
  client: string;
  key: string; // empty if the client was refused
  tool: string; // empty if the client was refused
  result: 'ok' | 'failed' | 'refused';
};

export function getMCPConfig() {
  return http.get('/api/mcp/config');
}

export function setMCPEnabled(enabled: boolean) {
  return http.post('/api/mcp/config', { enabled });
}

// The answer holds the key, which the server cannot show again.
export function createMCPKey(name: string, expiresInDays: number) {
  return http.post('/api/mcp/keys', { name, expiresInDays });
}

export function revokeMCPKey(id: string) {
  return http.request({ method: 'delete', url: `/api/mcp/keys/${encodeURIComponent(id)}` });
}

export function getMCPActivity() {
  return http.get('/api/mcp/activity');
}
