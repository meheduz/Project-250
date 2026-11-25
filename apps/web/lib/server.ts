import "server-only";
import { NextResponse } from "next/server";
import { secureCookies, sessionCookieName } from "./session-cookie";

// Name of the httpOnly cookie that holds the API token. Page scripts never see it.
export const SESSION_COOKIE = sessionCookieName();

// Largest request body forwarded to the API, and how long to wait for it.
export const MAX_BODY_BYTES = 1024 * 1024;
export const UPSTREAM_TIMEOUT_MS = 15_000;

export function apiURL(path: string): string {
  const base = process.env.CAMPUSFLOW_API_URL;
  if (!base) {
    throw new Error("CAMPUSFLOW_API_URL is not set");
  }
  return `${base.replace(/\/$/, "")}/api/v1${path}`;
}

export function cookieOptions(expires?: Date) {
  return {
    httpOnly: true,
    sameSite: "strict" as const,
    secure: secureCookies(),
    path: "/",
    ...(expires ? { expires } : {}),
  };
}

// sameOrigin decides whether a state-changing request came from this app's
// own pages, following the OWASP CSRF cheat sheet: Sec-Fetch-Site first (set
// by every current browser and impossible for page scripts to forge), then
// Origin compared with the configured public origin. A request with neither
// is refused: this app's pages always send them, so only non-browser clients
// lack both, and those have no business here. SameSite=Strict on the session
// cookie is a further layer.
export function sameOrigin(request: Request): boolean {
  const fetchSite = request.headers.get("sec-fetch-site");
  if (fetchSite) return fetchSite === "same-origin";
  const origin = request.headers.get("origin");
  if (!origin || origin === "null") return false;
  try {
    return new URL(origin).host === publicHost(request);
  } catch {
    return false;
  }
}

// publicHost is the host browsers use for this app. CAMPUSFLOW_APP_ORIGIN is
// authoritative. Without it the Host header is used; X-Forwarded-Host is
// ignored because anyone who can reach the server directly could set it.
function publicHost(request: Request): string {
  const configured = process.env.CAMPUSFLOW_APP_ORIGIN;
  if (configured) return new URL(configured).host;
  return request.headers.get("host") ?? new URL(request.url).host;
}

// clientIP is the browser's address as the reverse proxy (Caddy) reported it,
// passed on so the API can rate-limit per client. The API only believes it
// from this server's address.
export function clientIP(request: Request): string | undefined {
  return request.headers.get("x-forwarded-for")?.split(",")[0].trim() || undefined;
}

// upstreamHeaders are the headers sent to the API with every request.
//
// With CAMPUSFLOW_PROXY_SECRET set (the web app on Vercel, the API on the
// internet), every request carries that secret, which the API requires, and
// the browser's address goes in X-CampusFlow-Client-IP, which the API believes
// only next to the secret. On Vercel, X-Forwarded-For is set by Vercel's edge
// and holds the real client address. Without the secret (Docker Compose), the
// address goes in X-Forwarded-For, which the API believes only from this
// server's fixed address.
export function upstreamHeaders(request: Request, extra: Record<string, string> = {}): Record<string, string> {
  const ip = clientIP(request);
  const secret = process.env.CAMPUSFLOW_PROXY_SECRET;
  if (secret) {
    return { ...extra, "X-CampusFlow-Proxy-Secret": secret, ...(ip ? { "X-CampusFlow-Client-IP": ip } : {}) };
  }
  return { ...extra, ...(ip ? { "X-Forwarded-For": ip } : {}) };
}

// readBody returns the request body, or null when it exceeds MAX_BODY_BYTES.
export async function readBody(request: Request): Promise<string | null> {
  const declared = Number(request.headers.get("content-length") ?? "0");
  if (declared > MAX_BODY_BYTES) return null;
  const text = await request.text();
  return new TextEncoder().encode(text).byteLength > MAX_BODY_BYTES ? null : text;
}

// upstreamFailure answers for an API that did not respond. On a free hosting
// plan the API sleeps when idle and takes up to a minute to wake, so a
// timeout says so instead of failing with a bare server error.
export function upstreamFailure(error: unknown): NextResponse {
  const timedOut = error instanceof DOMException && error.name === "TimeoutError";
  return NextResponse.json(
    {
      error: timedOut
        ? "The server is starting up, which can take up to a minute after a quiet spell. Please try again shortly."
        : "The server cannot be reached right now. Please try again in a minute.",
    },
    { status: timedOut ? 504 : 502, headers: { "Cache-Control": "no-store" } },
  );
}

export async function readError(response: Response): Promise<string> {
  try {
    const body = (await response.json()) as { error?: string };
    return body.error ?? response.statusText;
  } catch {
    return response.statusText;
  }
}

// downloadHeaders picks the headers the API proxy sends back. JSON is the
// default; CSV (exports, import templates) and PDF (routines) from a
// successful response are passed on as files, with their Content-Disposition
// only when it is a plain attachment name.
export function downloadHeaders(ok: boolean, contentType: string | null, disposition: string | null): Record<string, string> {
  const type = (contentType ?? "").split(";")[0].trim();
  const file = ok && (type === "text/csv" || type === "application/pdf");
  const headers: Record<string, string> = { "Content-Type": !file ? "application/json" : type === "text/csv" ? "text/csv; charset=utf-8" : "application/pdf" };
  if (file && disposition && /^attachment; filename="[\w.-]+"$/.test(disposition)) headers["Content-Disposition"] = disposition;
  return headers;
}
