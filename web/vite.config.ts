import react from '@vitejs/plugin-react';
import { defineConfig, loadEnv } from 'vite';

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', 'NANOKVM_');

  return {
    plugins: [react()],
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
