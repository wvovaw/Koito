import { describe, expect, it } from "vitest";

import { countryFlag } from "./unresolved";

describe("countryFlag", () => {
  it("builds a regional indicator flag from a two-letter country code", () => {
    expect(countryFlag("gb")).toBe("🇬🇧");
    expect(countryFlag("GB")).toBe("🇬🇧");
  });

  it("returns an empty string for missing or invalid country codes", () => {
    expect(countryFlag("")).toBe("");
    expect(countryFlag("USA")).toBe("");
    expect(countryFlag("G1")).toBe("");
  });
});
