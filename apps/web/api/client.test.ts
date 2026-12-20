import { afterEach, describe, expect, it, vi } from "vitest";

import { createApiKey, getAlbum, login, search } from "./api";
import { apiFetch, apiRequest, appendQueryParams, getApiBaseUrl, HttpError, resolveApiUrl } from "./client";

function mockFetch(response: Response) {
  return vi.spyOn(globalThis, "fetch").mockResolvedValue(response);
}

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

describe("resolveApiUrl", () => {
  it("resolves relative paths against the current origin", () => {
    expect(resolveApiUrl("/apis/web/v1/config")).toBe("http://localhost:3000/apis/web/v1/config");
  });

  it("keeps absolute http(s) URLs unchanged", () => {
    expect(resolveApiUrl("https://example.com/apis/web/v1/config?q=1#top")).toBe(
      "https://example.com/apis/web/v1/config?q=1#top",
    );
  });

  it("normalizes leading and duplicate slashes while preserving query and hash", () => {
    expect(resolveApiUrl("//apis//web/v1//config?q=a#hash")).toBe("http://localhost:3000/apis/web/v1/config?q=a#hash");
  });

  it("uses an explicit base URL and trims its trailing slashes", () => {
    expect(resolveApiUrl("/apis/x", "https://api.example.com/")).toBe("https://api.example.com/apis/x");
  });

  it("supports VITE_API_BASE_URL", () => {
    vi.stubEnv("VITE_API_BASE_URL", "https://api.example.com/");
    expect(getApiBaseUrl()).toBe("https://api.example.com/");
    expect(resolveApiUrl("/apis/x")).toBe("https://api.example.com/apis/x");
  });

  it("falls back when window is unavailable (SSR/Node)", () => {
    vi.stubGlobal("window", undefined);
    expect(getApiBaseUrl()).toBe("http://localhost:3000");
    expect(resolveApiUrl("/apis/x")).toBe("http://localhost:3000/apis/x");
  });
});

describe("appendQueryParams", () => {
  it("serializes params, skips undefined values, and preserves existing query and hash", () => {
    expect(
      appendQueryParams("/apis/x?page=1#top", {
        limit: 10,
        q: "a b",
        artist_id: undefined,
      }),
    ).toBe("/apis/x?page=1&limit=10&q=a+b#top");
  });

  it("leaves the path unchanged when there is nothing to add", () => {
    expect(appendQueryParams("/apis/x?page=1")).toBe("/apis/x?page=1");
    expect(appendQueryParams("/apis/x?page=1", { page: undefined })).toBe("/apis/x?page=1");
  });
});

describe("apiRequest / apiFetch", () => {
  it("apiRequest fetches an absolute URL and forwards init", async () => {
    const fetchSpy = mockFetch(new Response("{}", { status: 200 }));
    const init: RequestInit = { method: "POST", body: "{}" };

    const response = await apiRequest("/apis/web/v1/login", init);

    expect(response.ok).toBe(true);
    expect(fetchSpy).toHaveBeenCalledWith("http://localhost:3000/apis/web/v1/login", init);
  });

  it("parses JSON and serializes query params", async () => {
    const fetchSpy = mockFetch(new Response(JSON.stringify({ items: [1, 2] }), { status: 200 }));

    const result = await apiFetch<{ items: number[] }>("/apis/web/v1/items?page=1", {
      limit: 2,
      cursor: undefined,
    });

    expect(result).toEqual({ items: [1, 2] });
    expect(fetchSpy).toHaveBeenCalledWith("http://localhost:3000/apis/web/v1/items?page=1&limit=2", undefined);
  });

  it("forwards method, headers, and body", async () => {
    const fetchSpy = mockFetch(new Response(JSON.stringify({ ok: true }), { status: 200 }));
    const init: RequestInit = {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ label: "key" }),
    };

    await apiFetch("/apis/web/v1/user/apikeys", undefined, init);

    expect(fetchSpy).toHaveBeenCalledWith("http://localhost:3000/apis/web/v1/user/apikeys", init);
  });

  it("returns undefined for 204 No Content", async () => {
    mockFetch(new Response(null, { status: 204 }));

    await expect(apiFetch("/apis/web/v1/listens/1")).resolves.toBeUndefined();
  });

  it("returns undefined for an empty successful response", async () => {
    mockFetch(new Response(null, { status: 200 }));

    await expect(apiFetch("/apis/web/v1/empty")).resolves.toBeUndefined();
  });

  it("throws when a successful response body is not valid JSON", async () => {
    mockFetch(new Response("<html>ok</html>", { status: 200 }));

    await expect(apiFetch("/apis/web/v1/html")).rejects.toThrow("Invalid JSON response (HTTP 200)");
  });

  it("throws HttpError with the backend error message and status", async () => {
    mockFetch(new Response(JSON.stringify({ error: "bad request" }), { status: 400 }));

    await expect(apiFetch("/apis/web/v1/bad")).rejects.toMatchObject({
      name: "HttpError",
      message: "bad request",
      status: 400,
      body: { error: "bad request" },
    });
  });

  it("handles non-JSON error bodies without throwing SyntaxError", async () => {
    mockFetch(new Response("Service Unavailable", { status: 503, statusText: "Service Unavailable" }));

    const error = await apiFetch("/apis/web/v1/bad").catch((e: unknown) => e);
    expect(error).toBeInstanceOf(HttpError);
    expect(error).toMatchObject({ message: "Service Unavailable", status: 503 });
  });

  it("handles empty error bodies with a status message", async () => {
    mockFetch(new Response(null, { status: 500, statusText: "Internal Server Error" }));

    const error = await apiFetch("/apis/web/v1/bad").catch((e: unknown) => e);
    expect(error).toBeInstanceOf(HttpError);
    expect(error).toMatchObject({ message: "HTTP 500 Internal Server Error", status: 500 });
  });
});

describe("api.ts uses the shared client", () => {
  it("fetches album and search requests with absolute URLs", async () => {
    const fetchSpy = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(new Response(JSON.stringify({ id: 42, title: "Album" }), { status: 200 }));

    await expect(getAlbum(42)).resolves.toMatchObject({ id: 42, title: "Album" });
    expect(fetchSpy).toHaveBeenCalledWith("http://localhost:3000/apis/web/v1/album/42", undefined);

    fetchSpy.mockResolvedValueOnce(
      new Response(JSON.stringify({ albums: [], artists: [], tracks: [] }), { status: 200 }),
    );
    await search("a b");
    expect(fetchSpy).toHaveBeenLastCalledWith("http://localhost:3000/apis/web/v1/search?q=a+b", undefined);
  });

  it("keeps Response-returning mutations working through apiRequest", async () => {
    const response = new Response(JSON.stringify({ ok: true }), { status: 200 });
    const fetchSpy = mockFetch(response);

    const result = await login("user", "pass", true);

    expect(result).toBe(response);
    expect(fetchSpy).toHaveBeenCalledWith("http://localhost:3000/apis/web/v1/login", {
      method: "POST",
      body: JSON.stringify({ username: "user", password: "pass", remember_me: true }),
      headers: { "Content-Type": "application/json" },
    });
  });

  it("throws the backend error message from createApiKey", async () => {
    mockFetch(new Response(JSON.stringify({ error: "label taken" }), { status: 409 }));

    await expect(createApiKey("duplicate")).rejects.toThrow("label taken");
  });
});
