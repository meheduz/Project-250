import { secureCookies, sessionCookieName } from "./session-cookie";

describe("session cookie", () => {
  afterEach(() => vi.unstubAllEnvs());
  it("uses the __Host- prefix over HTTPS", () => {
    vi.stubEnv("CAMPUSFLOW_APP_ORIGIN", "https://campus.example");
    expect(secureCookies()).toBe(true);
    expect(sessionCookieName()).toBe("__Host-campusflow_session");
  });
  it("keeps the bare name over plain HTTP", () => {
    vi.stubEnv("CAMPUSFLOW_APP_ORIGIN", "http://localhost:3000");
    expect(secureCookies()).toBe(false);
    expect(sessionCookieName()).toBe("campusflow_session");
  });
});
