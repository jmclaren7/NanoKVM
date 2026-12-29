import { http } from '@/lib/http.ts';

// install tailscale
// The device answers when it is done, and gives the download 20 minutes.
export function install() {
  return http.post('/api/extensions/tailscale/install', undefined, {
    timeout: 25 * 60 * 1000
  });
}

// update tailscale to the version that this release of the device offers
// The same download, and then the device tries the new version.
export function update() {
  return http.post('/api/extensions/tailscale/update', undefined, {
    timeout: 30 * 60 * 1000
  });
}

// uninstall tailscale
export function uninstall() {
  return http.post('/api/extensions/tailscale/uninstall');
}

// get tailscale status
export function getStatus() {
  return http.get('/api/extensions/tailscale/status');
}

// start tailscale
export function start() {
  return http.post('/api/extensions/tailscale/start');
}

// restart tailscale
export function restart() {
  return http.post('/api/extensions/tailscale/restart');
}

// stop tailscale
export function stop() {
  return http.post('/api/extensions/tailscale/stop');
}

// run tailscale up
export function up() {
  return http.post('/api/extensions/tailscale/up');
}

// run tailscale down
export function down() {
  return http.post('/api/extensions/tailscale/down');
}

// login tailscale
export function login() {
  return http.post('/api/extensions/tailscale/login');
}

// logout tailscale
export function logout() {
  return http.post('/api/extensions/tailscale/logout');
}
