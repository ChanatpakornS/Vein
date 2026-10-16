import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

// Vitest runs the screens in jsdom. Next's router is not there; the setup
// file stands in for next/navigation (src/test/navigation.ts).
export default defineConfig({
  plugins: [react()],
  // tsconfig.json's paths: '@/…' is src/….
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
    include: ['src/**/*.test.{ts,tsx}', 'app/**/*.test.{ts,tsx}'],
    css: false,
  },
});
