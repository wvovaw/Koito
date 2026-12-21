import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { server } from "../../../test/mocks/server";
import { checkForUpdate, getLatestRelease, isNewerVersion, LATEST_RELEASE_URL } from "./updateCheck";

describe("updateCheck", () => {
  it("uses the fork's releases endpoint", () => {
    expect(LATEST_RELEASE_URL).toBe("https://api.github.com/repos/wvovaw/Koito/releases/latest");
  });

  it("compares semantic versions", () => {
    expect(isNewerVersion("1.2.3", "1.2.4")).toBe(true);
    expect(isNewerVersion("1.2.3", "1.2.3")).toBe(false);
    expect(isNewerVersion("1.2.3", "1.2.2")).toBe(false);
    expect(isNewerVersion("dev", "1.2.3")).toBe(false);
    expect(isNewerVersion("1.2.3", "not-a-version")).toBe(false);
  });

  it("fetches the latest release and reports update availability", async () => {
    const requested: string[] = [];
    server.use(
      http.get(LATEST_RELEASE_URL, ({ request }) => {
        requested.push(request.url);
        return HttpResponse.json({
          tag_name: "v2.0.0",
          html_url: "https://github.com/wvovaw/Koito/releases/tag/v2.0.0",
          name: "v2.0.0",
          body: "",
        });
      }),
    );

    await expect(getLatestRelease()).resolves.toMatchObject({ tag_name: "v2.0.0" });
    await expect(checkForUpdate("1.9.0")).resolves.toBe(true);
    await expect(checkForUpdate("2.0.0")).resolves.toBe(false);
    expect(requested).toEqual([LATEST_RELEASE_URL, LATEST_RELEASE_URL, LATEST_RELEASE_URL]);
  });

  it("returns false when the release has no valid tag", async () => {
    server.use(
      http.get(LATEST_RELEASE_URL, () =>
        HttpResponse.json({
          html_url: "https://github.com/wvovaw/Koito/releases/latest",
          name: "",
          body: "",
        }),
      ),
    );

    await expect(checkForUpdate("1.0.0")).resolves.toBe(false);
  });

  it("normalizes failed release requests into ApiError", async () => {
    server.use(http.get(LATEST_RELEASE_URL, () => HttpResponse.json({ error: "rate limited" }, { status: 403 })));

    await expect(getLatestRelease()).rejects.toMatchObject({
      name: "ApiError",
      status: 403,
      message: "rate limited",
    });
  });
});
