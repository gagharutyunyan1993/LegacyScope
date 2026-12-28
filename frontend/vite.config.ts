import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vitest/config';

// The built page can load only its own files and cannot send anything elsewhere.
// Inline styles are allowed because React Flow positions its nodes with them.
const POLICY = [
  "default-src 'none'",
  "script-src 'self'",
  "worker-src 'self'",
  "style-src 'self' 'unsafe-inline'",
  "font-src 'self'",
  "img-src 'self' data:",
  "connect-src 'self'",
  "base-uri 'none'",
  "form-action 'none'",
].join('; ');

/** Not in the development server, which needs inline scripts. */
const contentSecurityPolicy: Plugin = {
  name: 'content-security-policy',
  apply: 'build',
  transformIndexHtml: () => [{ tag: 'meta', attrs: { 'http-equiv': 'Content-Security-Policy', content: POLICY }, injectTo: 'head-prepend' }],
};

export default defineConfig({
  // Relative addresses, so the built files can be in any directory of a server.
  base: './',
  plugins: [react(), contentSecurityPolicy],
  build: { license: { fileName: 'licenses.md' }, assetsInlineLimit: 0, chunkSizeWarningLimit: 1700 },
  test: { include: ['tests/unit/**/*.test.ts'], environment: 'node' },
});
