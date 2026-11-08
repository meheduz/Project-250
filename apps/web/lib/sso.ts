import "server-only";
import { secureCookies } from "./session-cookie";

// The sign-in attempt in progress: state, nonce and PKCE verifier from the
// API, plus where to go afterwards. Kept in an httpOnly cookie for 10 minutes.
export type Attempt = { state: string; nonce: string; verifier: string; next: string };

export function attemptCookieName(): string {
  return secureCookies() ? "__Host-campusflow_sso" : "campusflow_sso";
}

export function attemptCookieOptions() {
  return {
    httpOnly: true,
    // Lax, not Strict: the identity provider sends the browser back with a
    // cross-site top-level navigation, which Strict cookies do not join.
    sameSite: "lax" as const,
    secure: secureCookies(),
    path: "/",
    maxAge: 600,
  };
}

// Only same-site paths are accepted, so the flow cannot send people elsewhere.
export function safeNext(value: string | null | undefined): string {
  return value && value.startsWith("/") && !value.startsWith("//") && !value.startsWith("/\\") ? value : "/dashboard";
}

// sameValue compares two strings in constant time for equal lengths.
export function sameValue(a: string, b: string): boolean {
  if (a.length !== b.length || a.length === 0) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return diff === 0;
}

// publicURL builds an absolute URL on this app for redirects. Behind Caddy
// request.url is the internal address, so the configured origin wins.
export function publicURL(path: string, request: Request): URL {
  const origin = process.env.CAMPUSFLOW_APP_ORIGIN ?? `${new URL(request.url).protocol}//${request.headers.get("host") ?? new URL(request.url).host}`;
  return new URL(path, origin);
}
