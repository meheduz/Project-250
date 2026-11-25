vi.mock("server-only", () => ({}));
const cookieSet = vi.fn();
vi.mock("next/headers", () => ({ cookies: async () => ({ set: cookieSet, get: () => undefined, delete: vi.fn() }) }));
import { POST } from "./route";

const login = (body: unknown) =>
  new Request("http://localhost:3000/api/session", {
    method: "POST",
    headers: { "sec-fetch-site": "same-origin", "content-type": "application/json", "x-forwarded-for": "198.51.100.4" },
    body: JSON.stringify(body),
  });

const apiOK = () =>
  new Response(JSON.stringify({ data: { token: "t", user_id: "u1", role: "admin", expires_at: "2030-01-01T00:00:00Z" } }), { status: 200 });

describe("POST /api/session with Turnstile", () => {
  const fetchMock = vi.fn();
  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
    vi.stubEnv("CAMPUSFLOW_API_URL", "http://api.test");
  });
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it("skips the check entirely when the secret is unset", async () => {
    vi.stubEnv("TURNSTILE_SECRET_KEY", "");
    fetchMock.mockResolvedValueOnce(apiOK());
    const response = await POST(login({ email: "a@b.c", password: "pw" }));
    expect(response.status).toBe(200);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(String(fetchMock.mock.calls[0][0])).toContain("/auth/login");
  });

  it("refuses sign-in without a token and never reaches the API", async () => {
    vi.stubEnv("TURNSTILE_SECRET_KEY", "secret-1");
    const response = await POST(login({ email: "a@b.c", password: "pw" }));
    expect(response.status).toBe(400);
    expect((await response.json()).error).toMatch(/not a robot/);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("refuses sign-in when Cloudflare rejects the token", async () => {
    vi.stubEnv("TURNSTILE_SECRET_KEY", "secret-1");
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ success: false })));
    const response = await POST(login({ email: "a@b.c", password: "pw", turnstileToken: "bad" }));
    expect(response.status).toBe(403);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("verifies the token with the client IP, then forwards the login without it", async () => {
    vi.stubEnv("TURNSTILE_SECRET_KEY", "secret-1");
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ success: true }))).mockResolvedValueOnce(apiOK());
    const response = await POST(login({ email: "a@b.c", password: "pw", turnstileToken: "good" }));
    expect(response.status).toBe(200);
    const form = fetchMock.mock.calls[0][1].body as URLSearchParams;
    expect(form.get("remoteip")).toBe("198.51.100.4");
    expect(JSON.parse(fetchMock.mock.calls[1][1].body)).toEqual({ email: "a@b.c", password: "pw" });
    expect(cookieSet).toHaveBeenCalled();
  });
});
