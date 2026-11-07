import "server-only";

// Name of the httpOnly cookie that holds the API token. Page scripts never see it.
export const SESSION_COOKIE = "campusflow_session";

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
    secure: process.env.NODE_ENV === "production",
    path: "/",
    ...(expires ? { expires } : {}),
  };
}

// sameOrigin rejects cross-site state-changing requests. The SameSite=Strict
// cookie already blocks most of these; this is a second check.
export function sameOrigin(request: Request): boolean {
  const origin = request.headers.get("origin");
  if (!origin) return true;
  return new URL(origin).host === new URL(request.url).host;
}

export async function readError(response: Response): Promise<string> {
  try {
    const body = (await response.json()) as { error?: string };
    return body.error ?? response.statusText;
  } catch {
    return response.statusText;
  }
}
