import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { SESSION_COOKIE, UPSTREAM_TIMEOUT_MS, apiURL, readBody, sameOrigin, upstreamHeaders } from "../../../../lib/server";

const noStore = { "Cache-Control": "no-store" };

// Only these API areas are reachable through the proxy.
const allowed = new Set([
  "users", "facilities", "reservations", "schedules", "timetables", "terms",
  "departments", "programs", "courses", "sections", "events", "offerings", "faculty",
  "exams", "schools", "students", "me", "equipment", "loans", "maintenance", "notifications", "announcements", "audit", "reports",
  "imports", "exports", "calendar",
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
  const body = hasBody ? await readBody(request) : undefined;
  if (body === null) return NextResponse.json({ error: "request body is too large" }, { status: 413 });
  let response: Response;
  try {
    response = await fetch(apiURL("/" + path.map(encodeURIComponent).join("/") + search), {
      method: request.method,
      headers: upstreamHeaders(request, { Authorization: `Bearer ${token}`, ...(hasBody ? { "Content-Type": "application/json" } : {}) }),
      body,
      cache: "no-store",
      signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS),
    });
  } catch (error) {
    const timedOut = error instanceof DOMException && error.name === "TimeoutError";
    return NextResponse.json({ error: timedOut ? "the server took too long to answer" : "the server is unavailable" }, { status: timedOut ? 504 : 502, headers: noStore });
  }
  if (response.status === 401) store.delete(SESSION_COOKIE);
  if (response.status === 204) return new NextResponse(null, { status: 204, headers: noStore });
  // Buffered rather than streamed through: API responses are small, and the
  // browser always gets a complete, separately framed body. Only JSON and CSV
  // (exports and import templates) are passed on, never other types.
  const csv = response.ok && (response.headers.get("content-type") ?? "").startsWith("text/csv");
  const headers: Record<string, string> = { "Content-Type": csv ? "text/csv; charset=utf-8" : "application/json", ...noStore };
  const disposition = response.headers.get("content-disposition");
  if (csv && disposition && /^attachment; filename="[\w.-]+"$/.test(disposition)) headers["Content-Disposition"] = disposition;
  return new NextResponse(await response.arrayBuffer(), { status: response.status, headers });
}

export { forward as GET, forward as POST, forward as PUT, forward as PATCH, forward as DELETE };
