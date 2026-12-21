import { describe, expect, it } from "vitest";

import {
  getCurrentPage,
  getTimeframeQueryString,
  parseTimeframeQuery,
  withCountrySearchParams,
  withPageSearchParams,
  withSearchQueryParams,
} from "./query";

describe("world-map query helpers", () => {
  it("parses timeframe params and ignores empty values", () => {
    const params = new URLSearchParams("period=week&year=2026&month=&week=12&q=ada");
    expect(parseTimeframeQuery(params)).toEqual({ period: "week", year: 2026, week: 12 });
    expect(parseTimeframeQuery(new URLSearchParams(""))).toEqual({});
    expect(parseTimeframeQuery(new URLSearchParams("period=bogus"))).toEqual({});
  });

  it("builds the timeframe query string in a stable order", () => {
    const params = new URLSearchParams("country=US&week=3&period=year&month=5&year=2026");
    expect(getTimeframeQueryString(params)).toBe("period=year&year=2026&month=5&week=3");
  });

  it("reads page with fallback to 1", () => {
    expect(getCurrentPage(new URLSearchParams(""))).toBe(1);
    expect(getCurrentPage(new URLSearchParams("page=4"))).toBe(4);
  });

  it("updates country params and drops q/page", () => {
    const params = new URLSearchParams("period=week&country=DE&q=ada&page=2");
    expect(withCountrySearchParams(params, "US").toString()).toBe("period=week&country=US");
  });

  it("updates page while preserving other params", () => {
    const params = new URLSearchParams("country=US&q=ada&page=2");
    expect(withPageSearchParams(params, 3).toString()).toBe("country=US&q=ada&page=3");
  });

  it("updates or removes search query and drops page", () => {
    const params = new URLSearchParams("country=US&q=ada&page=2");
    expect(withSearchQueryParams(params, "grace").toString()).toBe("country=US&q=grace");
    expect(withSearchQueryParams(params, "").toString()).toBe("country=US");
  });
});
