import { defineConfig, devices } from "@playwright/test";

// Accessibility checks against a running CampusFlow. Set CAMPUSFLOW_E2E_URL,
// CAMPUSFLOW_E2E_EMAIL and CAMPUSFLOW_E2E_PASSWORD (a super admin, so every
// page is reachable), then run: npm run test:a11y
export default defineConfig({
  testDir: "e2e",
  timeout: 60_000,
  retries: 0,
  reporter: [["list"]],
  use: {
    baseURL: process.env.CAMPUSFLOW_E2E_URL ?? "https://localhost",
    ignoreHTTPSErrors: true,
    trace: "off",
  },
  projects: [
    { name: "setup", testMatch: /auth\.setup\.ts/ },
    { name: "desktop", dependencies: ["setup"], use: { ...devices["Desktop Chrome"], storageState: "e2e/.auth/session.json" } },
    // WCAG 1.4.10 reflow: content must work at 320 CSS pixels wide.
    { name: "phone", dependencies: ["setup"], use: { ...devices["Desktop Chrome"], viewport: { width: 320, height: 640 }, storageState: "e2e/.auth/session.json" } },
  ],
});
