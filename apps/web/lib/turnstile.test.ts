vi.mock("server-only", () => ({}));
import { turnstileEnabled, verifyTurnstile } from "./turnstile";

const reply = (body: unknown) => vi.fn(async () => new Response(JSON.stringify(body), { headers: { "Content-Type": "application/json" } }));

describe("verifyTurnstile", () => {
  afterEach(() => vi.unstubAllEnvs());

  it("is disabled and passes everything when the secret is unset", async () => {
    vi.stubEnv("TURNSTILE_SECRET_KEY", "");
    const fetchImpl = reply({ success: false });
    expect(turnstileEnabled()).toBe(false);
    expect(await verifyTurnstile(undefined, undefined, fetchImpl)).toEqual({ ok: true });
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it("sends the secret, token and remote IP to Cloudflare and accepts success", async () => {
    vi.stubEnv("TURNSTILE_SECRET_KEY", "secret-1");
    const fetchImpl = reply({ success: true });
    expect(turnstileEnabled()).toBe(true);
    expect(await verifyTurnstile("tok", "203.0.113.7", fetchImpl)).toEqual({ ok: true });
    const [url, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("https://challenges.cloudflare.com/turnstile/v0/siteverify");
    const form = init.body as URLSearchParams;
    expect(form.get("secret")).toBe("secret-1");
    expect(form.get("response")).toBe("tok");
    expect(form.get("remoteip")).toBe("203.0.113.7");
  });

  it("rejects a token Cloudflare does not accept", async () => {
    vi.stubEnv("TURNSTILE_SECRET_KEY", "secret-1");
    const result = await verifyTurnstile("bad", undefined, reply({ success: false, "error-codes": ["invalid-input-response"] }));
    expect(result).toMatchObject({ ok: false, status: 403 });
  });

  it("rejects a missing or malformed token without calling Cloudflare", async () => {
    vi.stubEnv("TURNSTILE_SECRET_KEY", "secret-1");
    const fetchImpl = reply({ success: true });
    for (const token of [undefined, "", 42, "x".repeat(3000)]) {
      const result = await verifyTurnstile(token, undefined, fetchImpl);
      expect(result).toMatchObject({ ok: false, status: 400 });
      if (!result.ok) expect(result.error).toMatch(/not a robot/);
    }
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it("fails closed when Cloudflare can't be reached", async () => {
    vi.stubEnv("TURNSTILE_SECRET_KEY", "secret-1");
    const fetchImpl = vi.fn(async () => {
      throw new Error("network down");
    });
    expect(await verifyTurnstile("tok", undefined, fetchImpl)).toMatchObject({ ok: false, status: 503 });
  });
});
