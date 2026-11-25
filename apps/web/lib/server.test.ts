vi.mock("server-only", () => ({}));
import { clientIP, downloadHeaders, readBody, sameOrigin, upstreamFailure, upstreamHeaders, MAX_BODY_BYTES } from "./server";

const request = (headers: Record<string, string>, body?: string) =>
  new Request("http://0.0.0.0:3000/api/v1/facilities", { method: "POST", headers, body });

describe("sameOrigin", () => {
  afterEach(() => vi.unstubAllEnvs());

  it("trusts Sec-Fetch-Site first", () => {
    expect(sameOrigin(request({ "sec-fetch-site": "same-origin" }))).toBe(true);
    for (const site of ["cross-site", "same-site", "none"]) {
      expect(sameOrigin(request({ "sec-fetch-site": site, origin: "http://localhost:3000", host: "localhost:3000" }))).toBe(false);
    }
  });
  it("falls back to Origin against the Host header, not the listen address", () => {
    expect(sameOrigin(request({ origin: "http://localhost:53000", host: "localhost:53000" }))).toBe(true);
    expect(sameOrigin(request({ origin: "https://evil.example", host: "campus.example" }))).toBe(false);
  });
  it("prefers the configured public origin and ignores X-Forwarded-Host", () => {
    vi.stubEnv("CAMPUSFLOW_APP_ORIGIN", "https://campus.example");
    expect(sameOrigin(request({ origin: "https://campus.example", host: "web:3000" }))).toBe(true);
    expect(sameOrigin(request({ origin: "https://evil.example", host: "web:3000", "x-forwarded-host": "evil.example" }))).toBe(false);
  });
  it("refuses requests with neither header, and opaque origins", () => {
    expect(sameOrigin(request({ host: "campus.example" }))).toBe(false);
    expect(sameOrigin(request({ origin: "null", host: "campus.example" }))).toBe(false);
  });
});

describe("request helpers", () => {
  afterEach(() => vi.unstubAllEnvs());

  it("forwards the client address in X-Forwarded-For without a proxy secret", () => {
    expect(upstreamHeaders(request({ "x-forwarded-for": "198.51.100.7" }), { Accept: "x" })).toEqual({ Accept: "x", "X-Forwarded-For": "198.51.100.7" });
  });
  it("sends the proxy secret and client address header when a secret is set", () => {
    vi.stubEnv("CAMPUSFLOW_PROXY_SECRET", "s".repeat(32));
    expect(upstreamHeaders(request({ "x-forwarded-for": "198.51.100.7, 10.0.0.1" }))).toEqual({
      "X-CampusFlow-Proxy-Secret": "s".repeat(32),
      "X-CampusFlow-Client-IP": "198.51.100.7",
    });
    expect(upstreamHeaders(request({}))).toEqual({ "X-CampusFlow-Proxy-Secret": "s".repeat(32) });
  });
  it("takes the client address from the proxy's X-Forwarded-For", () => {
    expect(clientIP(request({ "x-forwarded-for": "198.51.100.7, 10.0.0.1" }))).toBe("198.51.100.7");
    expect(clientIP(request({}))).toBeUndefined();
  });
  it("caps request bodies", async () => {
    expect(await readBody(request({}, "{}"))).toBe("{}");
    expect(await readBody(request({}, "x".repeat(MAX_BODY_BYTES + 1)))).toBeNull();
    expect(await readBody(request({ "content-length": String(MAX_BODY_BYTES + 1) }, "{}"))).toBeNull();
  });
});

describe("downloadHeaders", () => {
  it("passes CSV and PDF files on with a safe attachment name", () => {
    expect(downloadHeaders(true, "application/pdf", 'attachment; filename="routine-CSE_A.pdf"')).toEqual({
      "Content-Type": "application/pdf",
      "Content-Disposition": 'attachment; filename="routine-CSE_A.pdf"',
    });
    expect(downloadHeaders(true, "text/csv; charset=utf-8", null)).toEqual({ "Content-Type": "text/csv; charset=utf-8" });
  });
  it("answers JSON for everything else, errors and odd names", () => {
    expect(downloadHeaders(true, "text/html", 'attachment; filename="x.html"')).toEqual({ "Content-Type": "application/json" });
    expect(downloadHeaders(false, "application/pdf", null)).toEqual({ "Content-Type": "application/json" });
    expect(downloadHeaders(true, "application/pdf", 'inline; filename="../x.pdf"')).toEqual({ "Content-Type": "application/pdf" });
  });
});

describe("upstreamFailure", () => {
  it("explains a timeout as the server starting up", async () => {
    const response = upstreamFailure(new DOMException("timed out", "TimeoutError"));
    expect(response.status).toBe(504);
    expect(response.headers.get("cache-control")).toBe("no-store");
    expect(((await response.json()) as { error: string }).error).toMatch(/starting up/);
  });
  it("reports other failures as unreachable", async () => {
    const response = upstreamFailure(new TypeError("fetch failed"));
    expect(response.status).toBe(502);
    expect(((await response.json()) as { error: string }).error).toMatch(/cannot be reached/);
  });
});
