import { describe, expect, it } from "vitest";

import { normalizePage, parseChartQuery } from "./query";

describe("chart query helpers", () => {
  it.each([
    [null, 1],
    ["", 1],
    ["0", 1],
    ["-2", 1],
    ["1.5", 1],
    ["abc", 1],
    ["1", 1],
    ["2", 2],
  ])("normalizes page %s to %s", (value, expected) => {
    expect(normalizePage(value)).toBe(expected);
  });

  it("parses page, period and numeric params", () => {
    const params = new URLSearchParams(
      "page=3&period=week&limit=50&year=2026&month=4&week=12&from=10&to=20&artist_id=1&album_id=2&track_id=3",
    );

    expect(parseChartQuery(params)).toEqual({
      page: 3,
      period: "week",
      limit: 50,
      year: 2026,
      month: 4,
      week: 12,
      from: 10,
      to: 20,
      artist_id: 1,
      album_id: 2,
      track_id: 3,
    });
  });

  it("defaults to page 1 and ignores missing or non-numeric params", () => {
    expect(parseChartQuery(new URLSearchParams())).toEqual({ page: 1 });
    expect(parseChartQuery(new URLSearchParams("page=0&limit=abc&year="))).toEqual({
      page: 1,
      year: 0,
    });
    expect(parseChartQuery(new URLSearchParams("period=bogus&page=2"))).toEqual({ page: 2 });
  });
});
