import { http } from '@/lib/http';

export type UserRole = 'admin' | 'user';

export type Permission =
  | 'console.view'
  | 'console.control'
  | 'power'
  | 'medium.attach'
  | 'library.read'
  | 'library.write'
  | 'terminal'
  | 'device'
  | 'network'
  | 'update'
  | 'mcp'
  | 'tailscale';

// Group names the party a grant reaches: the console this account watches, the
// machine behind it, the media library on this device, the device itself, or
// the services that reach it on their own.
export type PermissionGroup = 'console' | 'target' | 'library' | 'host' | 'services';

// Risk states how far a grant reaches. There are two levels: a plain grant, and
// the grants that amount to full device control, which the editor marks and
// names before the grants are saved.
export type PermissionRisk = 'info' | 'warn';

// PermissionDescriptor is one catalog entry as the server serves it. The editor
// renders the catalog instead of keeping its own copy of the model, so labels,
// groups and implied grants cannot drift from what the server enforces.
export type PermissionDescriptor = {
  id: Permission;
  group: PermissionGroup;
  risk: PermissionRisk;
  implies?: Permission[];
};

export type Account = {
  username: string;
  role: UserRole;
  // The effective grants: the stored set plus everything it implies.
  permissions: Permission[];
  // The server refuses every other request until this account has changed its
  // password. Only the signed-in account carries it.
  mustChangePassword?: boolean;
};

export type User = Account & {
  enabled: boolean;
  systemAccount?: boolean;
};
export function login(username: string, password: string) {
  const data = {
    username,
    password
  };
  return http.post('/api/auth/login', data);
}

export function logout() {
  return http.post('/api/auth/logout');
}

export function getAccount() {
  return http.get('/api/auth/account');
}

export function changePassword(currentPassword: string, password: string) {
  return http.post('/api/auth/password', { currentPassword, password });
}

export function getUsers() {
  return http.get('/api/auth/users');
}

export function getPermissions() {
  return http.get('/api/auth/permissions');
}

export function createUser(
  username: string,
  password: string,
  role: UserRole,
  permissions?: Permission[]
) {
  return http.post('/api/auth/users', { username, password, role, permissions });
}

// revokeMcpKeys asks the server to revoke the MCP API keys that the account created
// when the change takes the mcp grant away; without it they keep working.
export function updateUser(
  username: string,
  data: Partial<Pick<User, 'role' | 'enabled' | 'permissions'>> & { revokeMcpKeys?: boolean }
) {
  return http.request({
    method: 'put',
    url: `/api/auth/users/${encodeURIComponent(username)}`,
    data
  });
}

export function deleteUser(username: string, revokeMcpKeys = false) {
  // DELETE carries no body the server reads, so the choice goes in the query.
  return http.request({
    method: 'delete',
    url: `/api/auth/users/${encodeURIComponent(username)}`,
    params: revokeMcpKeys ? { revokeMcpKeys: true } : undefined
  });
}

export function resetUserPassword(username: string, password: string) {
  return http.post(`/api/auth/users/${encodeURIComponent(username)}/password`, { password });
}
