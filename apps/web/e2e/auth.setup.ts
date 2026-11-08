import { expect, test as setup } from "@playwright/test";

// Signs in once and saves the session, so the page checks don't each sign in
// (which would also trip the login rate limit).
export const sessionFile = "e2e/.auth/session.json";

setup("sign in", async ({ page }) => {
  const email = process.env.CAMPUSFLOW_E2E_EMAIL;
  const password = process.env.CAMPUSFLOW_E2E_PASSWORD;
  setup.skip(!email || !password, "set CAMPUSFLOW_E2E_EMAIL and CAMPUSFLOW_E2E_PASSWORD");
  await page.goto("/login");
  await page.getByLabel("Email").fill(email!);
  await page.getByLabel("Password").fill(password!);
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL("**/dashboard");
  await expect(page.getByRole("navigation", { name: "Main" })).toBeVisible();
  await page.context().storageState({ path: sessionFile });
});
