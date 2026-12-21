import { describe, expect, it } from "vitest";

import { getMapCountries, MAP_VIEW_BOX } from "./worldMap";

describe("getMapCountries", () => {
  it("maps known ISO codes with non-empty names and paths", () => {
    const countries = getMapCountries();
    const byCode = new Map(countries.map((country) => [country.code, country]));

    expect(countries.length).toBeGreaterThan(0);
    expect(new Set(countries.map((country) => country.code)).size).toBe(countries.length);
    for (const country of countries) {
      expect(country.code).not.toBe("");
      expect(country.path).not.toBe("");
    }
    for (const code of ["US", "DE"]) {
      const country = byCode.get(code);
      expect(country).toBeDefined();
      expect(country?.name).not.toBe("");
      expect(country?.path).not.toBe("");
    }
  });

  it("uses the fixed SVG viewBox shared with the world map component", () => {
    expect(MAP_VIEW_BOX).toBe("0 0 960 500");
  });

  it("caches the computed countries between calls", () => {
    expect(getMapCountries()).toBe(getMapCountries());
  });
});
