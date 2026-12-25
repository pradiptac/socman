import { defineConfig, devices } from "@playwright/test";

const port = 3100;

export default defineConfig({
  testDir: "tests/e2e",
  forbidOnly: !!process.env.CI,
  // Files run in parallel. Each one changes only accounts that no other file uses.
  workers: 3,
  reporter: [["list"]],
  use: {
    actionTimeout: 10_000,
    baseURL: `http://localhost:${port}`,
    timezoneId: "Asia/Kolkata", // As at the seeded societies. Their day may differ from that of the server.
    screenshot: "only-on-failure",
    contextOptions: { reducedMotion: "reduce" },
  },
  projects: [{ name: "chromium", use: devices["Desktop Chrome"] }],
  webServer: {
    command: `bash tests/e2e/stack.sh ${port}`,
    url: `http://localhost:${port}/login`,
    reuseExistingServer: false,
    timeout: 120_000,
    gracefulShutdown: { signal: "SIGTERM", timeout: 5_000 },
  },
});
