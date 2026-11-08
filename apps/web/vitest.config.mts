import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  // e2e/ holds Playwright checks that run against a live app (npm run test:a11y).
  test: { environment: "jsdom", globals: true, setupFiles: ["./vitest.setup.ts"], exclude: ["node_modules/**", "e2e/**"] },
});
