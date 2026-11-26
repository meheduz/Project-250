import "server-only";

const VERIFY_URL = "https://challenges.cloudflare.com/turnstile/v0/siteverify";

// The login form sends the widget's token in this field; it is removed
// before the body goes to the API.
export const TURNSTILE_FIELD = "turnstileToken";

export type TurnstileResult = { ok: true } | { ok: false; status: number; error: string };

// turnstileEnabled is true when the secret key is set. Without it the check
// is skipped, so deploying before the keys exist does not lock anyone out.
export function turnstileEnabled(): boolean {
  return !!process.env.TURNSTILE_SECRET_KEY;
}

// verifyTurnstile asks Cloudflare whether the token is genuine and unused.
export async function verifyTurnstile(token: unknown, remoteIP?: string, fetchImpl: typeof fetch = fetch): Promise<TurnstileResult> {
  const secret = process.env.TURNSTILE_SECRET_KEY;
  if (!secret) return { ok: true };
  if (typeof token !== "string" || token === "" || token.length > 2048) {
    return { ok: false, status: 400, error: "Complete the “I'm not a robot” check before signing in." };
  }
  const form = new URLSearchParams({ secret, response: token });
  if (remoteIP) form.set("remoteip", remoteIP);
  try {
    const response = await fetchImpl(VERIFY_URL, { method: "POST", body: form, cache: "no-store", signal: AbortSignal.timeout(10_000) });
    const result = (await response.json()) as { success?: boolean };
    if (result.success === true) return { ok: true };
    return { ok: false, status: 403, error: "The “I'm not a robot” check failed or expired. Please try it again." };
  } catch {
    return { ok: false, status: 503, error: "Couldn't reach the “I'm not a robot” check service. Please try again." };
  }
}
