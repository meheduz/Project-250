import { NextResponse } from "next/server";
import { UPSTREAM_TIMEOUT_MS, apiURL, upstreamHeaders } from "../../../../lib/server";
import { attemptCookieName, attemptCookieOptions, publicURL, safeNext, type Attempt } from "../../../../lib/sso";

// GET starts single sign-on: the API creates the attempt, this keeps its
// secrets in a cookie and sends the browser to the identity provider.
export async function GET(request: Request) {
  const next = safeNext(new URL(request.url).searchParams.get("next"));
  let start: { url: string; state: string; nonce: string; verifier: string };
  try {
    const response = await fetch(apiURL("/auth/oidc/start"), {
      method: "POST",
      headers: upstreamHeaders(request),
      cache: "no-store",
      signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS),
    });
    const body = (await response.json()) as { data?: typeof start; error?: string };
    if (!response.ok || !body.data) throw new Error(body.error ?? "single sign-on is unavailable");
    start = body.data;
  } catch (error) {
    const message = error instanceof Error ? error.message : "single sign-on is unavailable";
    return NextResponse.redirect(publicURL(`/login?sso_error=${encodeURIComponent(message)}`, request), 303);
  }
  const attempt: Attempt = { state: start.state, nonce: start.nonce, verifier: start.verifier, next };
  const response = NextResponse.redirect(start.url, 303);
  response.cookies.set(attemptCookieName(), JSON.stringify(attempt), attemptCookieOptions());
  response.headers.set("Cache-Control", "no-store");
  return response;
}
