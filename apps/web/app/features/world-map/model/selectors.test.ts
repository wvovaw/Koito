import { describe, expect, it } from "vitest";

import type { ArtistCountriesResponse } from "~/shared/api/client";

import {
  artistCountLabel,
  buildCountryCounts,
  getExtraCountries,
  getSelectedCountryCount,
  getSelectedCountryName,
  hasNoArtists,
  isUnknownCountry,
} from "./selectors";

const mapData: ArtistCountriesResponse = {
  countries: [
    { country: "US", artist_count: 2 },
    { country: "SU", artist_count: 1 },
  ],
  unknown_artist_count: 3,
  pending_artist_count: 0,
  country_backfill_active: false,
};

describe("world-map selectors", () => {
  it("formats artist counts in singular and plural", () => {
    expect(artistCountLabel(1)).toBe("1 artist");
    expect(artistCountLabel(2)).toBe("2 artists");
  });

  it("detects the unknown country case-insensitively", () => {
    expect(isUnknownCountry("Unknown")).toBe(true);
    expect(isUnknownCountry("US")).toBe(false);
    expect(isUnknownCountry(null)).toBe(false);
  });

  it("builds uppercase country counts and null-safe empty counts", () => {
    expect(buildCountryCounts(mapData)).toEqual({ US: 2, SU: 1 });
    expect(buildCountryCounts(null)).toEqual({});
  });

  it("returns countries without a map shape", () => {
    expect(getExtraCountries(mapData, new Set(["US"]))).toEqual([{ country: "SU", artist_count: 1 }]);
    expect(getExtraCountries(null, new Set(["US"]))).toEqual([]);
  });

  it("resolves selected country name and count", () => {
    expect(getSelectedCountryName(null)).toBe("");
    expect(getSelectedCountryName("unknown")).toBe("Unknown");
    expect(getSelectedCountryName("US")).toBe("United States");
    expect(getSelectedCountryCount(mapData, null)).toBe(0);
    expect(getSelectedCountryCount(mapData, "unknown")).toBe(3);
    expect(getSelectedCountryCount(mapData, "us")).toBe(2);
    expect(getSelectedCountryCount(mapData, "FR")).toBe(0);
  });

  it("detects periods without any artists", () => {
    expect(hasNoArtists(null)).toBe(false);
    expect(hasNoArtists({ ...mapData, countries: [], unknown_artist_count: 0 })).toBe(true);
    expect(hasNoArtists({ ...mapData, countries: [], unknown_artist_count: 1 })).toBe(false);
  });
});
