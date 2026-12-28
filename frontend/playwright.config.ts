import { defineConfig, devices } from '@playwright/test';

const PORT = 4319;

// The tests use the built files, because only they have the content security policy.
export default defineConfig({
  testDir: 'tests/e2e',
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  reporter: 'list',
  use: { ...devices['Desktop Chrome'], baseURL: `http://localhost:${PORT}`, viewport: { width: 1440, height: 900 }, trace: 'retain-on-failure' },
  projects: [
    { name: 'explorer', testIgnore: /large/ },
    { name: 'large', testMatch: /large/, fullyParallel: false, workers: 1 },
  ],
  webServer: { command: `npm run build && npm run preview -- --port ${PORT} --strictPort`, port: PORT, reuseExistingServer: false },
});
