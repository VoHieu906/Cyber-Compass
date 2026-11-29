import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError } from "./client";

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
}

describe("api client", () => {
  const fetchMock = vi.fn<typeof fetch>();

  beforeEach(() => {
    vi.stubGlobal("fetch", fetchMock);
    document.cookie = "XSRF-TOKEN=abc%3D123; path=/";
  });

  afterEach(() => {
    fetchMock.mockReset();
    vi.unstubAllGlobals();
    document.cookie = "XSRF-TOKEN=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/";
  });

  it("unwraps the data envelope and sends credentials", async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { data: { status: "ok" } }));

    await expect(api.get("/api/v1/health")).resolves.toEqual({ status: "ok" });

    const [url, init] = fetchMock.mock.calls[0];
    expect(String(url)).toMatch(/\/api\/v1\/health$/);
    expect(init?.credentials).toBe("include");
    expect((init?.headers as Record<string, string>)["X-XSRF-TOKEN"]).toBeUndefined();
  });

  it("sends the decoded XSRF token on mutating requests", async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { data: null }));

    await api.post("/api/v1/auth/logout");

    const headers = fetchMock.mock.calls[0][1]?.headers as Record<string, string>;
    expect(headers["X-XSRF-TOKEN"]).toBe("abc=123");
  });

  it("serializes query parameters and skips undefined values", async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(200, { data: [] }));

    await api.get("/api/v1/courses", { query: { q: "dns", page: 2, sort: undefined } });

    const url = new URL(String(fetchMock.mock.calls[0][0]));
    expect(url.searchParams.get("q")).toBe("dns");
    expect(url.searchParams.get("page")).toBe("2");
    expect(url.searchParams.has("sort")).toBe(false);
  });

  it("reads problem details into ApiError, with issues and field errors by path", async () => {
    fetchMock.mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          type: "about:blank",
          status: 422,
          code: "validation_failed",
          title: "The request is not valid.",
          issues: [
            { path: "email", code: "required", message: "This field is required." },
            {
              path: "sections.3.payload.items.0",
              code: "min_length",
              params: { min: 2 },
              message: "Use at least 2 characters.",
            },
          ],
        }),
        { status: 422, headers: { "content-type": "application/problem+json" } },
      ),
    );

    const error = await api.post("/api/v1/auth/register", {}).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiError);
    const apiError = error as ApiError;
    expect(apiError.isValidation).toBe(true);
    expect(apiError.code).toBe("validation_failed");
    expect(apiError.message).toBe("The request is not valid.");
    expect(apiError.issues).toHaveLength(2);
    expect(apiError.fieldErrors).toEqual({
      email: ["This field is required."],
      "sections.3.payload.items.0": ["Use at least 2 characters."],
    });
  });

  it("keeps the problem code of a refusal without issues", async () => {
    fetchMock.mockResolvedValueOnce(
      new Response(
        JSON.stringify({
          type: "about:blank",
          status: 403,
          code: "cross_origin",
          title: "Requests from this origin are not allowed.",
        }),
        {
          status: 403,
          headers: { "content-type": "application/problem+json" },
        },
      ),
    );

    const error = (await api.post("/api/v1/me/password", {}).catch((e: unknown) => e)) as ApiError;

    expect(error.status).toBe(403);
    expect(error.code).toBe("cross_origin");
    expect(error.fieldErrors).toEqual({});
  });

  it("reports network failures as status 0", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));

    const error = (await api.get("/api/v1/health").catch((e: unknown) => e)) as ApiError;

    expect(error.status).toBe(0);
    expect(error.code).toBe("network_error");
  });
});
