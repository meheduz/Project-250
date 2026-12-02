import { expect, test, type APIRequestContext } from "@playwright/test";

// The main workflow end to end, through the browser's own session: set up a
// small term, generate its timetable with the real worker, review it, move a
// session, approve, publish, and see the classes on the schedule and the
// section's routine. Each run uses its own codes and a term in a year no
// other run uses, so it can run against a database that already has data.

const run = Date.now().toString(36).toUpperCase();
const signedIn = Boolean(process.env.CAMPUSFLOW_E2E_EMAIL && process.env.CAMPUSFLOW_E2E_PASSWORD);

type Body = Record<string, unknown>;

async function send(request: APIRequestContext, baseURL: string, method: string, path: string, data?: Body) {
  const response = await request.fetch(`/api/v1${path}`, { method, data, headers: { Origin: baseURL } });
  const text = await response.text();
  expect(response.ok(), `${method} ${path}: ${response.status()} ${text}`).toBeTruthy();
  return text ? (JSON.parse(text).data as Body) : {};
}

test("generate, review, edit, approve and publish a timetable", async ({ page, baseURL }, info) => {
  test.skip(!signedIn, "set CAMPUSFLOW_E2E_EMAIL and CAMPUSFLOW_E2E_PASSWORD");
  test.skip(info.project.name !== "desktop", "runs once, on desktop");
  test.setTimeout(180_000);
  const api = (method: string, path: string, data?: Body) => send(page.request, baseURL!, method, path, data);
  const id = (body: Body) => body.id as number;

  // Academic records for one department, two sections and three courses.
  const department = id(await api("POST", "/departments", { name: `E2E ${run}`, code: `E${run}`.slice(0, 10) }));
  const program = id(await api("POST", "/programs", { department_id: department, name: `BSc ${run}`, code: `B${run}`.slice(0, 10) }));
  const sections = [];
  for (const name of ["A", "B"]) {
    sections.push(id(await api("POST", "/sections", { program_id: program, name, semester: 1, student_count: 40 })));
  }
  const teachers = [];
  for (const n of [1, 2]) {
    const user = await api("POST", "/users", {
      email: `t${n}-${run.toLowerCase()}@example.com`, full_name: `Teacher ${n} ${run}`, role: "faculty", password: `e2e-${run}-password-${n}`,
    });
    teachers.push(user.id as string);
  }
  const year = 2100 + (Date.now() % 800);
  const term = id(await api("POST", "/terms", { name: `E2E ${run}`, starts_on: `${year}-01-10`, ends_on: `${year}-05-20` }));
  const courses = [];
  for (const n of [1, 2, 3]) {
    courses.push(id(await api("POST", "/courses", { department_id: department, code: `C${run}${n}`.slice(-10), title: `Course ${n}`, credits: 3 })));
  }
  for (const section of sections) {
    for (const [i, course] of courses.entries()) {
      await api("POST", "/offerings", { course_id: course, section_id: section, faculty_id: teachers[i % 2], term_id: term, weekly_sessions: 2 });
    }
  }
  await api("POST", "/facilities", { code: `R${run}`.slice(0, 10), name: `Room ${run}`, capacity: 60 });

  // Generate from the term's records and wait for the worker.
  const job = await api("POST", `/terms/${term}/generate`, {
    days: [7, 1, 2, 3, 4],
    periods: [{ start: 540, end: 600 }, { start: 600, end: 660 }, { start: 675, end: 735 }, { start: 840, end: 900 }],
  });
  await expect
    .poll(async () => (await api("GET", `/schedules/jobs/${id(job)}`)).status, { timeout: 120_000, intervals: [1000] })
    .toBe("completed");

  // Review the draft in the browser.
  const draft = id(await api("POST", "/timetables", { job_id: id(job) }));
  await page.goto(`/timetables/${draft}`);
  await expect(page.getByRole("heading", { name: `Timetable #${draft}` })).toBeVisible();
  await expect(page.getByRole("heading", { name: "12 sessions" })).toBeVisible();

  // Move the first session to Thursday 14:00 if that is free; the API checks
  // every rule, so the page shows either the new time or the reason.
  await page.getByLabel("Day").selectOption({ label: "Thursday" });
  await page.getByLabel("From").fill("14:00");
  await page.getByLabel("Until").fill("15:00");
  await page.getByRole("button", { name: "Move session" }).click();
  await expect(page.getByText(/cannot move there/).or(page.locator("#move-session option", { hasText: "Thursday 14:00" }))).toBeAttached();

  // A super admin may approve their own draft, then publish it.
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByText("Approved", { exact: false }).first()).toBeVisible();
  page.once("dialog", (dialog) => dialog.accept());
  await page.getByRole("button", { name: "Publish" }).click();
  await expect(page.getByText(/This is the published timetable/)).toBeVisible();

  // Everyone sees it on the section's weekly routine.
  const published = await api("GET", `/terms/${term}/timetable`);
  expect(published.status).toBe("published");
  const routine = await api("GET", `/sections/${sections[0]}/routine?term_id=${term}`);
  expect(JSON.stringify(routine)).toContain(`C${run}1`.slice(-10));
});
