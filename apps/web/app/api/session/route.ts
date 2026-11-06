import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { SESSION_COOKIE, apiURL, cookieOptions, readError, sameOrigin } from "../../../lib/server";

type Token = { token: string; user_id: string; role: string; expires_at: string };

// POST signs in: the API token is stored in an httpOnly cookie and only the
// user id and role are returned to the page.
export async function POST(request: Request) {
  if (!sameOrigin(request)) return NextResponse.json({ error: "cross-site request" }, { status: 403 });
  const response = await fetch(apiURL("/auth/login"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: await request.text(),
    cache: "no-store",
  });
  if (!response.ok) {
    return NextResponse.json({ error: await readError(response) }, { status: response.status });
  }
  const { data } = (await response.json()) as { data: Token };
  (await cookies()).set(SESSION_COOKIE, data.token, cookieOptions(new Date(data.expires_at)));
  return NextResponse.json({ data: { user_id: data.user_id, role: data.role } });
}

// GET returns the signed-in user, or 401.
export async function GET() {
  const store = await cookies();
  const token = store.get(SESSION_COOKIE)?.value;
  if (!token) return NextResponse.json({ error: "not signed in" }, { status: 401 });
  const response = await fetch(apiURL("/auth/me"), { headers: { Authorization: `Bearer ${token}` }, cache: "no-store" });
  if (response.status === 401) store.delete(SESSION_COOKIE);
  return new NextResponse(response.body, { status: response.status, headers: { "Content-Type": "application/json" } });
}

// DELETE signs out: the token is revoked in the API and the cookie removed.
export async function DELETE(request: Request) {
  if (!sameOrigin(request)) return NextResponse.json({ error: "cross-site request" }, { status: 403 });
  const store = await cookies();
  const token = store.get(SESSION_COOKIE)?.value;
  if (token) {
    await fetch(apiURL("/auth/logout"), { method: "POST", headers: { Authorization: `Bearer ${token}` }, cache: "no-store" }).catch(() => undefined);
  }
  store.delete(SESSION_COOKIE);
  return new NextResponse(null, { status: 204 });
}
