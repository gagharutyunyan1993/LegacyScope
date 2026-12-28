import { defineConfig } from 'vitest/config';

// Measurements of the time. Nothing else should run at the same time.
export default defineConfig({ test: { include: ['tests/performance/**/*.test.ts'], environment: 'node', fileParallelism: false, silent: false, reporters: ['verbose'], testTimeout: 120_000 } });
