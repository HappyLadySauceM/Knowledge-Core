import { defineConfig } from "@playwright/test";
const testPort = process.env.KNOWLEDGE_CORE_WEB_TEST_PORT ?? "45468";
const testUrl = `http://127.0.0.1:${testPort}`;

export default defineConfig({
  testDir: "./tests/e2e",
  fullyParallel: true,
  workers: 2,
  timeout: 30000,
  expect: { timeout: 10000 },
  reporter: "list",
  use: {
    baseURL: testUrl,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  webServer: {
    command: "pnpm start",
    url: testUrl,
    reuseExistingServer: false,
    timeout: 60000,
    env: { PORT: testPort, HOSTNAME: "127.0.0.1" },
  },
  projects: [
    ...[
      { name: "desktop", width: 1440, height: 1000 },
      { name: "tablet", width: 1024, height: 1000 },
      { name: "mobile", width: 390, height: 844 },
    ].flatMap((view) =>
      ["light", "dark"].map((color) => ({
        name: `${view.name}-${color}`,
        testMatch: "visual.spec.ts",
        use: {
          browserName: "chromium" as const,
          viewport: { width: view.width, height: view.height },
          colorScheme: color as "light" | "dark",
        },
      })),
    ),
    {
      name: "interactions",
      testMatch: [
        "interactions.spec.ts",
        "workspace.spec.ts",
        "knowledge.spec.ts",
        "attachments.spec.ts",
        "memory.spec.ts",
        "previews.spec.ts",
      ],
      use: {
        browserName: "chromium",
        viewport: { width: 1440, height: 1000 },
        colorScheme: "light",
      },
    },
  ],
});
