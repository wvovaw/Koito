import { afterEach, describe, expect, it, vi } from "vitest";

import {
  ApiError,
  createClient,
  fetchExternalJson,
  getApiBaseUrl,
  isPeriod,
  subscribeApiErrors,
  unwrap,
  type Artist,
  type Config,
  type CreatedApiKey,
  type ImageUploadRequest,
} from "./client";

function createFetchMock(handler: (request: Request) => Response | Promise<Response>) {
  const requests: Request[] = [];
  const fetch = vi.fn(async (request: Request) => {
    requests.push(request);
    return handler(request);
  });
  return { fetch, requests };
}

function jsonResponse(payload: unknown, status = 200) {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

describe("isPeriod", () => {
  it("accepts only generated period values", () => {
    expect(["day", "week", "month", "year", "all_time"].every(isPeriod)).toBe(true);
    expect(isPeriod("bogus")).toBe(false);
    expect(isPeriod(null)).toBe(false);
  });
});

describe("getApiBaseUrl", () => {
  it("prefers VITE_API_BASE_URL over the current origin", () => {
    vi.stubEnv("VITE_API_BASE_URL", "https://api.example.com/");
    expect(getApiBaseUrl()).toBe("https://api.example.com/");
  });

  it("uses the current origin and falls back to localhost when window is unavailable", () => {
    expect(getApiBaseUrl()).toBe("http://localhost:3000");

    vi.stubGlobal("window", undefined);
    expect(getApiBaseUrl()).toBe("http://localhost:3000");
  });
});

describe("createClient", () => {
  it("builds absolute URLs, substitutes path params and serializes query params", async () => {
    const { fetch, requests } = createFetchMock(() =>
      jsonResponse({
        id: 7,
        name: "Ada",
        musicbrainz_id: null,
        aliases: [],
        image: { xs: "", small: "", medium: "", large: "", xl: "" },
        listen_count: 1,
        time_listened: 60,
        first_listen: 0,
        all_time_rank: 0,
      }),
    );
    const api = createClient({ baseUrl: "https://api.example.com/", fetch });

    const artist = await unwrap(
      await api.GET("/apis/web/v1/artist/{id}", {
        params: {
          path: { id: 7 },
        },
      }),
    );

    const typedArtist: Artist = artist;
    expect(typedArtist.name).toBe("Ada");
    expect(requests).toHaveLength(1);
    const url = new URL(requests[0].url);
    expect(url.origin).toBe("https://api.example.com");
    expect(url.pathname).toBe("/apis/web/v1/artist/7");
    expect(requests[0].method).toBe("GET");
  });

  it("serializes typed query params", async () => {
    const { fetch, requests } = createFetchMock(() =>
      jsonResponse({ items: [], total_record_count: 0, items_per_page: 5, has_next_page: false, current_page: 2 }),
    );
    const api = createClient({ fetch });

    await unwrap(
      await api.GET("/apis/web/v1/top/albums", {
        params: { query: { limit: 5, page: 2, period: "week", artist_id: 1 } },
      }),
    );

    const url = new URL(requests[0].url);
    expect(url.pathname).toBe("/apis/web/v1/top/albums");
    expect(url.searchParams.get("limit")).toBe("5");
    expect(url.searchParams.get("page")).toBe("2");
    expect(url.searchParams.get("period")).toBe("week");
    expect(url.searchParams.get("artist_id")).toBe("1");
  });

  it("defaults the base URL to the current origin", async () => {
    const { fetch, requests } = createFetchMock(() => jsonResponse({ default_theme: "yuu" }));
    const api = createClient({ fetch });

    const config: Config = await unwrap(await api.GET("/apis/web/v1/config"));

    expect(config).toEqual({ default_theme: "yuu" });
    expect(requests[0].url).toBe("http://localhost:3000/apis/web/v1/config");
    expect(requests[0].credentials).toBe("same-origin");
  });

  it("encodes query values and passes headers and credentials", async () => {
    const { fetch, requests } = createFetchMock(() => jsonResponse({ artists: [], albums: [], tracks: [] }));
    const api = createClient({ fetch, credentials: "include" });

    await unwrap(
      await api.GET("/apis/web/v1/search", {
        params: { query: { q: "a b" } },
        headers: { Authorization: "Token secret" },
      }),
    );

    expect(requests[0].url).toBe("http://localhost:3000/apis/web/v1/search?q=a%20b");
    expect(requests[0].headers.get("Authorization")).toBe("Token secret");
    expect(requests[0].credentials).toBe("include");
  });

  it("sends JSON bodies with Content-Type: application/json and returns created data", async () => {
    const created: CreatedApiKey = {
      id: 1,
      key: "raw-key",
      label: "laptop",
      user_id: 1,
      created_at: "2026-01-01T00:00:00Z",
    };
    const { fetch, requests } = createFetchMock(() => jsonResponse(created, 201));
    const api = createClient({ fetch });

    const result = await unwrap(
      await api.POST("/apis/web/v1/user/apikeys", {
        body: { label: "laptop" },
      }),
    );

    expect(result).toEqual(created);
    expect(requests[0].method).toBe("POST");
    expect(requests[0].headers.get("content-type")).toBe("application/json");
    await expect(requests[0].text()).resolves.toBe(JSON.stringify({ label: "laptop" }));
  });

  it("keeps the multipart boundary when sending FormData", async () => {
    const { fetch, requests } = createFetchMock(() =>
      jsonResponse({ success: true, image: "00000000-0000-0000-0000-000000000000" }),
    );
    const api = createClient({ fetch });
    const form = new FormData();
    form.append("image_url", "https://example.com/cover.png");

    await unwrap(
      await api.PATCH("/apis/web/v1/artist/{id}/image", {
        params: { path: { id: 3 } },
        body: form as unknown as ImageUploadRequest,
      }),
    );

    const contentType = requests[0].headers.get("content-type");
    expect(contentType).toMatch(/^multipart\/form-data; boundary=/);
    expect(requests[0].headers.get("content-type")).not.toBe("application/json");
    await expect(requests[0].text()).resolves.toContain('name="image_url"');
  });

  it("returns undefined for 204 and empty 200 responses", async () => {
    const { fetch } = createFetchMock((request) =>
      request.url.endsWith("/logout") ? new Response(null, { status: 204 }) : new Response(null, { status: 200 }),
    );
    const api = createClient({ fetch });

    await expect(unwrap(await api.POST("/apis/web/v1/logout"))).resolves.toBeUndefined();
    await expect(unwrap(await api.GET("/apis/web/v1/health"))).resolves.toBeUndefined();
  });

  it("normalizes JSON, plain text, legacy text/plain JSON and empty error bodies", async () => {
    const responses = [
      jsonResponse({ error: "bad request" }, 400),
      new Response("Service Unavailable\n", { status: 503, statusText: "Service Unavailable" }),
      new Response('{"error":"legacy error"}\n', {
        status: 401,
        headers: { "Content-Type": "text/plain; charset=utf-8" },
      }),
      new Response(null, { status: 500, statusText: "Internal Server Error" }),
    ];
    const { fetch } = createFetchMock(() => responses.shift() ?? new Response(null, { status: 500 }));
    const api = createClient({ fetch });

    await expect(unwrap(await api.GET("/apis/web/v1/config"))).rejects.toMatchObject({
      name: "ApiError",
      status: 400,
      body: { error: "bad request" },
      message: "bad request",
    });
    await expect(unwrap(await api.GET("/apis/web/v1/config"))).rejects.toMatchObject({
      status: 503,
      message: "Service Unavailable",
    });
    await expect(unwrap(await api.GET("/apis/web/v1/config"))).rejects.toMatchObject({
      status: 401,
      body: { error: "legacy error" },
      message: "legacy error",
    });
    await expect(unwrap(await api.GET("/apis/web/v1/config"))).rejects.toMatchObject({
      status: 500,
      body: undefined,
      message: "HTTP 500 Internal Server Error",
    });
  });

  it("turns non-JSON 2xx bodies into ApiError instead of SyntaxError", async () => {
    const { fetch } = createFetchMock(
      () => new Response("<html>proxy page</html>", { status: 200, headers: { "Content-Type": "text/html" } }),
    );
    const api = createClient({ fetch });

    const error = await api.GET("/apis/web/v1/config").then(
      () => undefined,
      (cause: unknown) => cause,
    );

    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({
      status: 200,
      message: "Unexpected non-JSON response (HTTP 200)",
      body: "<html>proxy page</html>",
    });
  });

  it("normalizes network failures and aborts into ApiError with status 0 and cause", async () => {
    const networkCause = new TypeError("Failed to fetch");
    const network = createClient({
      fetch: vi.fn(async () => {
        throw networkCause;
      }),
    });

    const networkError = await network.GET("/apis/web/v1/config").then(
      () => undefined,
      (cause: unknown) => cause,
    );
    expect(networkError).toBeInstanceOf(ApiError);
    expect(networkError).toMatchObject({
      name: "ApiError",
      status: 0,
      aborted: false,
      body: undefined,
      message: "Network error: Failed to fetch",
      cause: networkCause,
    });

    const controller = new AbortController();
    controller.abort();
    const abortedFetch = vi.fn(async () => new Response(null, { status: 200 }));
    const abortApi = createClient({ fetch: abortedFetch });

    const abortError = await abortApi.GET("/apis/web/v1/config", { signal: controller.signal }).then(
      () => undefined,
      (cause: unknown) => cause,
    );
    expect(abortedFetch).not.toHaveBeenCalled();
    expect(abortError).toBeInstanceOf(ApiError);
    expect(abortError).toMatchObject({
      name: "ApiError",
      status: 0,
      aborted: true,
      message: "Request aborted",
    });
  });

  it("normalizes a rejected AbortError from fetch", async () => {
    const abortCause = new DOMException("The operation was aborted.", "AbortError");
    const api = createClient({
      fetch: vi.fn(async () => {
        throw abortCause;
      }),
    });

    const error = await api.GET("/apis/web/v1/config").then(
      () => undefined,
      (cause: unknown) => cause,
    );
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({
      status: 0,
      aborted: true,
      message: "Request aborted",
      cause: abortCause,
    });
  });

  it("passes ApiError thrown by fetch through unchanged", async () => {
    const apiError = new ApiError("custom failure", { status: 418 });
    const api = createClient({
      fetch: vi.fn(async () => {
        throw apiError;
      }),
    });

    await expect(api.GET("/apis/web/v1/config")).rejects.toBe(apiError);
  });

  it("notifies subscribers about 401/403 errors only and survives throwing listeners", async () => {
    const responses = [
      jsonResponse({ error: "unauthorized" }, 401),
      jsonResponse({ error: "forbidden" }, 403),
      jsonResponse({ error: "server error" }, 500),
      jsonResponse({ error: "expired" }, 401),
    ];
    const { fetch } = createFetchMock(() => responses.shift() ?? new Response(null, { status: 500 }));
    const api = createClient({ fetch });
    const seen: number[] = [];
    const unsubscribe = subscribeApiErrors((error) => seen.push(error.status));
    const unsubscribeThrowing = subscribeApiErrors(() => {
      throw new Error("listener failed");
    });

    await expect(unwrap(await api.GET("/apis/web/v1/config"))).rejects.toMatchObject({ status: 401 });
    await expect(unwrap(await api.GET("/apis/web/v1/config"))).rejects.toMatchObject({ status: 403 });
    await expect(unwrap(await api.GET("/apis/web/v1/config"))).rejects.toMatchObject({ status: 500 });
    expect(seen).toEqual([401, 403]);

    unsubscribe();
    unsubscribeThrowing();
    await expect(unwrap(await api.GET("/apis/web/v1/config"))).rejects.toMatchObject({ status: 401 });
    expect(seen).toEqual([401, 403]);
  });
});

describe("fetchExternalJson", () => {
  it("parses external JSON, handles empty 204 responses and rejects non-JSON successes", async () => {
    const responses = [
      jsonResponse({ tag_name: "v1.0.0" }),
      new Response(null, { status: 204 }),
      new Response("<html>not json</html>", { status: 200, headers: { "Content-Type": "text/html" } }),
    ];
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => responses.shift() ?? new Response(null, { status: 500 })),
    );

    await expect(fetchExternalJson("https://example.com/release")).resolves.toEqual({ tag_name: "v1.0.0" });
    await expect(fetchExternalJson("https://example.com/release")).resolves.toBeUndefined();
    await expect(fetchExternalJson("https://example.com/release")).rejects.toMatchObject({
      name: "ApiError",
      status: 200,
      message: "Unexpected non-JSON response (HTTP 200)",
      body: "<html>not json</html>",
    });
  });

  it("normalizes non-JSON error responses and network failures", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("Service Unavailable", { status: 503, statusText: "Service Unavailable" })),
    );
    await expect(fetchExternalJson("https://example.com/release")).rejects.toMatchObject({
      name: "ApiError",
      status: 503,
      message: "Service Unavailable",
      body: "Service Unavailable",
    });

    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new TypeError("Failed to fetch");
      }),
    );
    await expect(fetchExternalJson("https://example.com/release")).rejects.toMatchObject({
      name: "ApiError",
      status: 0,
      aborted: false,
      message: "Network error: Failed to fetch",
    });
  });
});
