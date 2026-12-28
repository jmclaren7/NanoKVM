import { http } from '@/lib/http.ts';

// get virtual devices status
export function getVirtualDevice() {
  return http.get('/api/vm/device/virtual');
}

// mount/unmount virtual device
export function updateVirtualDevice(device: string) {
  const data = {
    device
  };

  return http.post('/api/vm/device/virtual', data);
}

// allow the remote host to open the web UI and SSH over the virtual network
export function setUSBAccess(allow: boolean) {
  return http.post('/api/vm/device/virtual/access', { allow });
}
