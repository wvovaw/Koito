import { describe, expect, it } from "vitest";

import { getMapCountries } from "./worldMap";

describe("getMapCountries", () => {
  it("maps known ISO codes with non-empty names and paths", () => {
    const countries = getMapCountries();
    const byCode = new Map(countries.map((country) => [country.code, country]));

    expect(countries.length).toBeGreaterThan(0);
    for (const code of ["US", "DE"]) {
      const country = byCode.get(code);
      expect(country).toBeDefined();
      expect(country?.name).not.toBe("");
      expect(country?.path).not.toBe("");
    }
  });

  it("caches the computed countries between calls", () => {
    expect(getMapCountries()).toBe(getMapCountries());
  });
});
