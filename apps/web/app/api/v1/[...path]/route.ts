import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { SESSION_COOKIE, apiURL, sameOrigin } from "../../../../lib/server";

// Only these API areas are reachable through the proxy.
const allowed = new Set([
  "users", "facilities", "reservations", "schedules", "timetables", "terms",
  "departments", "programs", "courses", "sections", "events", "offerings", "faculty",
  "exams", "schools", "students", "me", "equipment", "loans", "maintenance", "notifications", "announcements", "audit", "reports",
]);

async function forward(request: Request, { params }: { params: Promise<{ path: string[] }> }) {
  const { path } = await params;
  // Of the auth endpoints only the password change is reachable: login and
  // logout go through /api/session so the token never reaches the page.
  const reachable = allowed.has(path[0]) || path.join("/") === "auth/password";
  if (!reachable || path.some((part) => part === ".." || part === "")) {
    return NextResponse.json({ error: "not found" }, { status: 404 });
  }
  if (request.method !== "GET" && !sameOrigin(request)) {
    return NextResponse.json({ error: "cross-site request" }, { status: 403 });
  }
  const store = await cookies();
  const token = store.get(SESSION_COOKIE)?.value;
  if (!token) return NextResponse.json({ error: "not signed in" }, { status: 401 });

  const search = new URL(request.url).search;
  const hasBody = request.method !== "GET" && request.method !== "DELETE";
  const response = await fetch(apiURL("/" + path.map(encodeURIComponent).join("/") + search), {
    method: request.method,
    headers: { Authorization: `Bearer ${token}`, ...(hasBody ? { "Content-Type": "application/json" } : {}) },
    body: hasBody ? await request.text() : undefined,
    cache: "no-store",
  });
  if (response.status === 401) store.delete(SESSION_COOKIE);
  if (response.status === 204) return new NextResponse(null, { status: 204 });
  return new NextResponse(response.body, { status: response.status, headers: { "Content-Type": "application/json" } });
}

export { forward as GET, forward as POST, forward as PUT, forward as PATCH, forward as DELETE };
