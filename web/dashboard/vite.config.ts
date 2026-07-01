/// <reference types="vitest/config" />
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    rollupOptions: {
      output: {
        // Split large, stable vendor libraries into their own chunks so the
        // app bundle doesn't trip the default 500 kB single-chunk warning
        // and so vendor code (which changes far less often than app code)
        // caches independently in the browser.
        manualChunks: {
          'vendor-react': ['react', 'react-dom', 'react-router-dom'],
          'vendor-mantine': [
            '@mantine/core',
            '@mantine/dates',
            '@mantine/hooks',
            '@mantine/notifications',
          ],
          'vendor-icons': ['@tabler/icons-react'],
        },
      },
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./vitest.setup.ts'],
    passWithNoTests: true,
    coverage: {
      provider: 'v8',
      thresholds: {
        statements: 70,
        branches: 50,
      },
    },
  },
});
