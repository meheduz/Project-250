import { NextResponse } from "next/server";
import { UPSTREAM_TIMEOUT_MS, apiURL, upstreamHeaders } from "../../../../lib/server";

// Calendar apps (Google, Outlook, Apple) fetch subscription feeds from their
// own servers, without a session: the secret token in the URL is the
// credential, and the API checks it. Only well-formed feed names are passed on.
const feedName = /^[A-Za-z0-9_-]{40,64}\.ics$/;

export async function GET(request: Request, { params }: { params: Promise<{ file: string }> }) {
  const { file } = await params;
  if (!feedName.test(file)) return NextResponse.json({ error: "not found" }, { status: 404 });
  let response: Response;
  try {
    response = await fetch(apiURL("/calendar/" + file), {
      headers: upstreamHeaders(request),
      cache: "no-store",
      signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS),
    });
  } catch {
    return NextResponse.json({ error: "the server is unavailable" }, { status: 502 });
  }
  if (!response.ok) return NextResponse.json({ error: "not found" }, { status: response.status === 429 ? 429 : 404 });
  return new NextResponse(await response.arrayBuffer(), {
    status: 200,
    headers: {
      "Content-Type": "text/calendar; charset=utf-8",
      "Cache-Control": "private, max-age=900",
      // Feeds are personal; keep them out of search engines and referrers.
      "X-Robots-Tag": "noindex",
      "Referrer-Policy": "no-referrer",
    },
  });
}
