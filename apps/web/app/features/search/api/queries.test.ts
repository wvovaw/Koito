import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { ApiError, type SearchResponse } from "~/shared/api/client";

import { artistAlpha } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { searchKeys } from "./keys";
import { fetchSearch, searchQueryOptions } from "./queries";

describe("search api", () => {
  it("encodes the query and returns typed search results", async () => {
    const response: SearchResponse = { artists: [artistAlpha], albums: [], tracks: [] };
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/search", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(response);
      }),
    );

    await expect(fetchSearch("a b & c")).resolves.toEqual(response);

    expect(requests).toHaveLength(1);
    expect(requests[0].pathname).toBe("/apis/web/v1/search");
    expect(requests[0].searchParams.get("q")).toBe("a b & c");
  });

  it("propagates API errors as ApiError", async () => {
    server.use(http.get("*/apis/web/v1/search", () => HttpResponse.json({ error: "search failed" }, { status: 500 })));

    const error = await fetchSearch("broken").then(
      () => undefined,
      (cause: unknown) => cause,
    );

    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({
      status: 500,
      message: "search failed",
      body: { error: "search failed" },
    });
  });

  it("builds query keys with optional scope and enables only non-empty queries", () => {
    expect(searchKeys.query("alpha")).toEqual(["search", "alpha"]);
    expect(searchKeys.query("alpha", 5)).toEqual(["search", "alpha", 5]);

    expect(searchQueryOptions("")).toMatchObject({ enabled: false, queryKey: ["search", ""] });
    expect(searchQueryOptions("alpha")).toMatchObject({ enabled: true, queryKey: ["search", "alpha"] });
    expect(searchQueryOptions("alpha", 5)).toMatchObject({ enabled: true, queryKey: ["search", "alpha", 5] });
  });
});
