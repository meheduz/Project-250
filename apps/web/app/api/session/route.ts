import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { SESSION_COOKIE, UPSTREAM_TIMEOUT_MS, apiURL, cookieOptions, readBody, readError, sameOrigin, upstreamFailure, upstreamHeaders } from "../../../lib/server";

const noStore = { "Cache-Control": "no-store" };

type Token = { token: string; user_id: string; role: string; expires_at: string };

// POST signs in: the API token is stored in an httpOnly cookie and only the
// user id and role are returned to the page.
export async function POST(request: Request) {
  if (!sameOrigin(request)) return NextResponse.json({ error: "cross-site request" }, { status: 403 });
  const body = await readBody(request);
  if (body === null) return NextResponse.json({ error: "request body is too large" }, { status: 413 });
  let response: Response;
  try {
    response = await fetch(apiURL("/auth/login"), {
      method: "POST",
      headers: upstreamHeaders(request, { "Content-Type": "application/json" }),
      body,
      cache: "no-store",
      signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS),
    });
  } catch (error) {
    return upstreamFailure(error);
  }
  if (!response.ok) {
    return NextResponse.json({ error: await readError(response) }, { status: response.status, headers: noStore });
  }
  const { data } = (await response.json()) as { data: Token };
  (await cookies()).set(SESSION_COOKIE, data.token, cookieOptions(new Date(data.expires_at)));
  return NextResponse.json({ data: { user_id: data.user_id, role: data.role } }, { headers: noStore });
}

// GET returns the signed-in user, or 401.
export async function GET(request: Request) {
  const store = await cookies();
  const token = store.get(SESSION_COOKIE)?.value;
  if (!token) return NextResponse.json({ error: "not signed in" }, { status: 401 });
  let response: Response;
  try {
    response = await fetch(apiURL("/auth/me"), {
      headers: upstreamHeaders(request, { Authorization: `Bearer ${token}` }),
      cache: "no-store",
      signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS),
    });
  } catch (error) {
    return upstreamFailure(error);
  }
  if (response.status === 401) store.delete(SESSION_COOKIE);
  return new NextResponse(response.body, { status: response.status, headers: { "Content-Type": "application/json", ...noStore } });
}

// DELETE signs out: the token is revoked in the API and the cookie removed.
export async function DELETE(request: Request) {
  if (!sameOrigin(request)) return NextResponse.json({ error: "cross-site request" }, { status: 403 });
  const store = await cookies();
  const token = store.get(SESSION_COOKIE)?.value;
  if (token) {
    await fetch(apiURL("/auth/logout"), {
      method: "POST",
      headers: upstreamHeaders(request, { Authorization: `Bearer ${token}` }),
      cache: "no-store",
      signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS),
    }).catch(() => undefined);
  }
  store.delete(SESSION_COOKIE);
  return new NextResponse(null, { status: 204 });
}
