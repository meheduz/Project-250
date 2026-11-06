import { ApiError, api } from "./api";

describe("api", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("sends JSON to the proxy and returns the body", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify({ data: [1] }), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    await expect(api("/facilities", { method: "POST", body: { a: 1 } })).resolves.toEqual({ data: [1] });
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/facilities", expect.objectContaining({ method: "POST", body: '{"a":1}' }));
  });

  it("throws the API error message with its status", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: "reservation conflict" }), { status: 409 })));
    const error = await api("/facilities/1/reservations").catch((err: unknown) => err);
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 409, message: "reservation conflict" });
  });

  it("returns nothing for 204", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 204 })));
    await expect(api("/reservations/1", { method: "DELETE" })).resolves.toBeUndefined();
  });
});
