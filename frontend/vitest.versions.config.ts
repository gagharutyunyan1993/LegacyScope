import { defineConfig } from 'vitest/config';

// Creates all stored reports several times, which is too slow for the unit tests.
export default defineConfig({ test: { include: ['tests/versions/**/*.test.ts'], environment: 'node' } });
