import * as api from '@/api/vm.ts';

// How long the server takes to restart.
const RESTART_TIME = 15 * 1000;

// The server answers first and restarts then. A lost answer does not mean that
// nothing changed, so only an answer counts as a failure.
async function changeAndReopen(request: Promise<{ code: number; msg: string }>, url?: string) {
  try {
    const rsp = await request;
    if (rsp.code !== 0) {
      return rsp;
    }
  } catch (err: any) {
    console.log(err);
    if (err.response) {
      return { code: -1, msg: String(err.message) };
    }
  }

  setTimeout(() => {
    if (url) {
      window.location.replace(url);
    } else {
      // A page opened over HTTP is redirected to HTTPS.
      window.location.reload();
    }
  }, RESTART_TIME);
  return null;
}

// Each of these returns null, or the answer of a server that refused.

export function switchHttps(enable: boolean) {
  const url = enable ? undefined : window.location.href.replace(/^https:/, 'http:');
  return changeAndReopen(api.setTLS(enable), url);
}

export function uploadCertificate(certificate: string, key: string) {
  return changeAndReopen(api.uploadCertificate(certificate, key));
}

export function renewCertificate() {
  return changeAndReopen(api.renewCertificate());
}

// The connection is not encrypted by the device or by a proxy. A page on this
// computer comes through a tunnel, such as SSH.
export function isPlainHttp() {
  const { protocol, hostname } = window.location;
  return protocol === 'http:' && !['localhost', '127.0.0.1', '[::1]'].includes(hostname);
}
