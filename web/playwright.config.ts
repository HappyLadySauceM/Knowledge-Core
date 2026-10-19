import { defineConfig } from "@playwright/test";
const port = Number(process.env.KNOWLEDGE_CORE_WEB_TEST_PORT || 45469);
export default defineConfig({
  testDir: "./tests/integration",
  workers: 1,
  fullyParallel: false,
  retries: 0,
  timeout: 60000,
  expect: { timeout: 10000 },
  reporter: "list",
  use: {
    baseURL: `https://localhost:${port}`,
    ignoreHTTPSErrors: true,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    viewport: { width: 1440, height: 1000 },
  },
  webServer: {
    command: "node scripts/real-test-server.mjs",
    url: `https://localhost:${port}/login`,
    ignoreHTTPSErrors: true,
    reuseExistingServer: false,
    timeout: 120000,
  },
});
