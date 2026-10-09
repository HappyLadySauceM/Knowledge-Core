import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./tests/e2e",
  fullyParallel: true,
  workers: 2,
  timeout: 30000,
  expect: { timeout: 10000 },
  reporter: "list",
  use: {
    baseURL: "http://127.0.0.1:45468",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  webServer: {
    command: "pnpm start",
    url: "http://127.0.0.1:45468",
    reuseExistingServer: false,
    timeout: 60000,
    env: { PORT: "45468", HOSTNAME: "127.0.0.1" },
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
        "directories.spec.ts",
      ],
      use: {
        browserName: "chromium",
        viewport: { width: 1440, height: 1000 },
        colorScheme: "light",
      },
    },
  ],
});
