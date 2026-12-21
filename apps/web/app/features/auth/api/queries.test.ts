import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { server } from "../../../../test/mocks/server";
import { apiKeysQueryOptions, fetchApiKeys } from "./queries";

const keys = [{ id: 1, label: "laptop", user_id: 1, created_at: "2026-01-01T00:00:00Z" }];

describe("auth API keys query", () => {
  it("fetches API key metadata through the typed client", async () => {
    let path: string | undefined;
    server.use(
      http.get("*/apis/web/v1/user/apikeys", ({ request }) => {
        path = new URL(request.url).pathname;
        return HttpResponse.json(keys);
      }),
    );

    await expect(fetchApiKeys()).resolves.toEqual(keys);
    expect(path).toBe("/apis/web/v1/user/apikeys");
    expect(apiKeysQueryOptions.queryKey).toEqual(["api-keys"]);
  });

  it("throws the server error message", async () => {
    server.use(
      http.get("*/apis/web/v1/user/apikeys", () => HttpResponse.json({ error: "unauthorized" }, { status: 401 })),
    );

    await expect(fetchApiKeys()).rejects.toThrow("unauthorized");
  });
});
