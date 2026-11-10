import { NextResponse } from "next/server";
import { UPSTREAM_TIMEOUT_MS, apiURL, upstreamHeaders } from "../../../../lib/server";

// Tells the login page whether to show the single sign-on button.
export async function GET(request: Request) {
  try {
    const response = await fetch(apiURL("/auth/oidc"), { headers: upstreamHeaders(request), cache: "no-store", signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS) });
    if (!response.ok) throw new Error(String(response.status));
    return NextResponse.json(await response.json(), { headers: { "Cache-Control": "no-store" } });
  } catch {
    return NextResponse.json({ data: { enabled: false, label: "" } }, { headers: { "Cache-Control": "no-store" } });
  }
}
