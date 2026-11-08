import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import { SESSION_COOKIE, UPSTREAM_TIMEOUT_MS, apiURL, cookieOptions, upstreamHeaders } from "../../../../lib/server";
import { attemptCookieName, publicURL, safeNext, sameValue, type Attempt } from "../../../../lib/sso";

type Token = { token: string; expires_at: string };

// GET is where the identity provider sends the browser back. The state must
// match the attempt cookie this browser got at the start, which stops another
// site from completing a sign-in for someone else.
export async function GET(request: Request) {
  const params = new URL(request.url).searchParams;
  const store = await cookies();
  const name = attemptCookieName();
  const raw = store.get(name)?.value;
  store.delete(name);
  const fail = (message: string) =>
    NextResponse.redirect(publicURL(`/login?sso_error=${encodeURIComponent(message)}`, request), 303);

  if (params.get("error")) {
    return fail(params.get("error_description") ?? "sign-in was cancelled or refused by your identity provider");
  }
  let attempt: Attempt;
  try {
    attempt = JSON.parse(raw ?? "") as Attempt;
  } catch {
    return fail("the sign-in attempt expired; start again");
  }
  const code = params.get("code") ?? "";
  if (!code || !sameValue(params.get("state") ?? "", attempt.state ?? "")) {
    return fail("the sign-in attempt expired or was tampered with; start again");
  }

  let response: Response;
  try {
    response = await fetch(apiURL("/auth/oidc/callback"), {
      method: "POST",
      headers: upstreamHeaders(request, { "Content-Type": "application/json" }),
      body: JSON.stringify({ code, verifier: attempt.verifier, nonce: attempt.nonce }),
      cache: "no-store",
      signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS),
    });
  } catch {
    return fail("CampusFlow is unavailable; try again shortly");
  }
  const body = (await response.json().catch(() => ({}))) as { data?: Token; error?: string };
  if (!response.ok || !body.data) return fail(body.error ?? "sign-in failed");
  store.set(SESSION_COOKIE, body.data.token, cookieOptions(new Date(body.data.expires_at)));
  return NextResponse.redirect(publicURL(safeNext(attempt.next), request), 303);
}
