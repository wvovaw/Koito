import { describe, expect, it } from "vitest";

import type { TrackRedirect } from "~/shared/api/client";

import { filterRedirects, parseRedirectFilter } from "./filters";

const image = { xs: "", small: "", medium: "", large: "", xl: "" };

function redirect(id: number, enabled: boolean): TrackRedirect {
  return {
    id,
    source_artist: "Source Artist",
    source_title: `Source ${id}`,
    target_track_id: 100 + id,
    target_title: `Target ${id}`,
    target_artist: "Target Artist",
    target_image: image,
    origin: "manual",
    enabled,
    created_at: "2026-01-01T00:00:00Z",
  };
}

describe("redirect filters", () => {
  it("parses the URL filter with fallback to all", () => {
    expect(parseRedirectFilter("active")).toBe("active");
    expect(parseRedirectFilter("paused")).toBe("paused");
    expect(parseRedirectFilter("all")).toBe("all");
    expect(parseRedirectFilter(null)).toBe("all");
    expect(parseRedirectFilter("bogus")).toBe("all");
  });

  it("filters redirects by enabled state", () => {
    const redirects = [redirect(1, true), redirect(2, false), redirect(3, true)];

    expect(filterRedirects(redirects, "all")).toBe(redirects);
    expect(filterRedirects(redirects, "active").map((item) => item.id)).toEqual([1, 3]);
    expect(filterRedirects(redirects, "paused").map((item) => item.id)).toEqual([2]);
    expect(filterRedirects([], "active")).toEqual([]);
  });
});
