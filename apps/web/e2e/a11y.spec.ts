import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

// Every page in the app, checked against WCAG 2.1 A and AA with axe-core.
// Automated checks find roughly a third to a half of WCAG issues; keyboard and
// screen reader testing by a person is still needed before a VPAT.
const pages = [
  "/dashboard",
  "/notifications",
  "/schedule",
  "/routine",
  "/exams",
  "/timetables",
  "/timetables/jobs",
  "/timetables/jobs/new",
  "/availability",
  "/academics",
  "/rooms",
  "/equipment",
  "/maintenance",
  "/reports",
  "/users",
  "/imports",
  "/audit",
  "/account",
  "/no-such-page",
];

const signedIn = Boolean(
  process.env.CAMPUSFLOW_E2E_EMAIL && process.env.CAMPUSFLOW_E2E_PASSWORD,
);

async function audit(page: Page, path: string) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
    .analyze();
  const problems = results.violations.map(
    (violation) =>
      `${path}: ${violation.id} (${violation.impact}) ${violation.help}\n  ${violation.nodes
        .map((node) => node.target.join(" "))
        .slice(0, 5)
        .join("\n  ")}`,
  );
  expect(problems, problems.join("\n")).toEqual([]);
}

async function settle(page: Page) {
  await page.waitForLoadState("networkidle");
  // Wait for loading placeholders to be replaced by content.
  await expect(page.getByText("Loading…")).toHaveCount(0, { timeout: 15_000 });
}

test.describe("signed out", () => {
  // Without the saved session.
  test.use({ storageState: { cookies: [], origins: [] } });

  test("sign-in page", async ({ page }) => {
    await page.goto("/login");
    await settle(page);
    await audit(page, "/login");
    // Errors are announced and labelled too.
    await page.getByRole("button", { name: "Sign in" }).click();
    await audit(page, "/login (with validation errors)");
  });
});

test.describe("signed-in pages", () => {
  test.skip(!signedIn, "set CAMPUSFLOW_E2E_EMAIL and CAMPUSFLOW_E2E_PASSWORD");

  for (const path of pages) {
    test(path, async ({ page }) => {
      await page.goto(path);
      await settle(page);
      await audit(page, path);
    });
  }

  test("import results", async ({ page }) => {
    await page.goto("/imports");
    await settle(page);
    await page.getByLabel("What to import").selectOption("rooms");
    await page.getByLabel("CSV file").setInputFiles({
      name: "rooms.csv",
      mimeType: "text/csv",
      buffer: Buffer.from("code,name,capacity\nZ-1,Room Z,not-a-number\n"),
    });
    await page.getByRole("button", { name: "Check file" }).click();
    await expect(page.getByRole("heading", { name: "Problems found" })).toBeVisible();
    await audit(page, "/imports (with problems)");
  });

  test("calendar link", async ({ page }) => {
    await page.goto("/account");
    await settle(page);
    await page.getByRole("button", { name: /Create link|Reset link/ }).click();
    await expect(page.getByLabel("Your private link")).toHaveValue(/\/api\/calendar\/[\w-]+\.ics$/);
    await audit(page, "/account (with calendar link)");
  });

  test("pages with details", async ({ page }) => {
    for (const [list, linkPattern] of [
      ["/rooms", /^\/rooms\/\d+$/],
      ["/timetables", /^\/timetables\/\d+$/],
      ["/timetables/jobs", /^\/timetables\/jobs\/\d+$/],
    ] as const) {
      await page.goto(list);
      await settle(page);
      const hrefs = await page
        .locator("a[href]")
        .evaluateAll((links) =>
          links.map((link) => link.getAttribute("href") ?? ""),
        );
      const detail = hrefs.find((href) => linkPattern.test(href));
      if (!detail) continue;
      await page.goto(detail);
      await settle(page);
      await audit(page, detail);
    }
  });
});
