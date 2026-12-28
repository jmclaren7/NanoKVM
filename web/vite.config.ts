import { rm } from 'node:fs/promises';
import { join } from 'node:path';

import react from '@vitejs/plugin-react';
import { defineConfig, loadEnv, type Plugin } from 'vite';

// Every build copies public/, but only the development server of `pnpm mocked`
// needs this file. It has to stay there, because msw updates it in place.
const omitMockServiceWorker: Plugin = {
  name: 'omit-mock-service-worker',
  apply: 'build',
  async writeBundle({ dir }) {
    if (dir) await rm(join(dir, 'mockServiceWorker.js'), { force: true });
  }
};

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', 'NANOKVM_');

  return {
    plugins: [react(), omitMockServiceWorker],
    resolve: {
      tsconfigPaths: true
    },
    server: {
      port: 3001,
      proxy: env.NANOKVM_URL
        ? {
            '/api': {
              target: env.NANOKVM_URL,
              // Keep the browser's Host: the device compares it with Origin.
              changeOrigin: false,
              ws: true,
              // The device's certificate is self-signed.
              secure: false
            }
          }
        : undefined
    },
    build: {
      chunkSizeWarningLimit: 1024
    }
  };
});
