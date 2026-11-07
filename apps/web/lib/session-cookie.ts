// Shared by middleware (which cannot import server-only modules) and the
// route handlers.

// secureCookies is true when the app is served over HTTPS: set by
// CAMPUSFLOW_APP_ORIGIN, falling back to production mode.
export function secureCookies(): boolean {
  const origin = process.env.CAMPUSFLOW_APP_ORIGIN;
  if (origin) return origin.startsWith("https://");
  return process.env.NODE_ENV === "production";
}

// Over HTTPS the cookie gets the __Host- prefix, which makes browsers insist
// on Secure, Path=/ and no Domain, so a sibling subdomain cannot plant or
// overwrite it. Browsers reject that prefix without Secure, so plain-HTTP
// development keeps the bare name.
export function sessionCookieName(): string {
  return secureCookies() ? "__Host-campusflow_session" : "campusflow_session";
}
