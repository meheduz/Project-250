import { NextResponse, type NextRequest } from "next/server";
import { sessionCookieName } from "./lib/session-cookie";

// Pages need a session cookie. Whether it is still valid is checked by the API
// on every request; an expired one sends the user back here.
export function middleware(request: NextRequest) {
  if (request.cookies.has(sessionCookieName())) return NextResponse.next();
  const login = new URL("/login", request.url);
  const next = request.nextUrl.pathname + request.nextUrl.search;
  if (next !== "/" && next !== "/dashboard") login.searchParams.set("next", next);
  return NextResponse.redirect(login);
}

export const config = {
  matcher: ["/((?!login|api|_next|favicon.ico).*)"],
};
