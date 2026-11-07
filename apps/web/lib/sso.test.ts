vi.mock("server-only", () => ({}));
import { publicURL, safeNext, sameValue } from "./sso";

describe("single sign-on helpers", () => {
  afterEach(() => vi.unstubAllEnvs());
  it("only follows same-site paths after sign-in", () => {
    expect(safeNext("/timetables/3")).toBe("/timetables/3");
    for (const bad of ["https://evil.example", "//evil.example", "/\\evil.example", "", null]) {
      expect(safeNext(bad)).toBe("/dashboard");
    }
  });
  it("compares state values exactly", () => {
    expect(sameValue("abc", "abc")).toBe(true);
    expect(sameValue("abc", "abd")).toBe(false);
    expect(sameValue("abc", "abcd")).toBe(false);
    expect(sameValue("", "")).toBe(false);
  });
  it("redirects to the public origin, not the internal address", () => {
    vi.stubEnv("CAMPUSFLOW_APP_ORIGIN", "https://campus.example");
    expect(publicURL("/dashboard", new Request("http://0.0.0.0:3000/api/sso/callback")).toString()).toBe("https://campus.example/dashboard");
  });
});
