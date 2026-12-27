import { describe, expect, it } from "vitest";

import { ApiError } from "~/shared/api/client";

import { countryFlag, parseArtistMbidConflict } from "./unresolved";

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

describe("parseArtistMbidConflict", () => {
  it("extracts the existing artist from a 409 ApiError body", () => {
    const error = new ApiError("musicbrainz id already in use", {
      status: 409,
      body: { error: "musicbrainz id already in use", existing_artist: { id: 7, name: "Пошлая Молли" } },
    });
    expect(parseArtistMbidConflict(error)).toEqual({ id: 7, name: "Пошлая Молли" });
  });

  it("returns null for non-conflict or malformed errors", () => {
    expect(parseArtistMbidConflict(new Error("conflict"))).toBeNull();
    expect(parseArtistMbidConflict(new ApiError("conflict", { status: 400, body: {} }))).toBeNull();
    expect(parseArtistMbidConflict(new ApiError("conflict", { status: 409 }))).toBeNull();
    expect(
      parseArtistMbidConflict(new ApiError("conflict", { status: 409, body: { existing_artist: null } })),
    ).toBeNull();
    expect(
      parseArtistMbidConflict(
        new ApiError("conflict", { status: 409, body: { existing_artist: { id: "7", name: "Artist" } } }),
      ),
    ).toBeNull();
    expect(
      parseArtistMbidConflict(
        new ApiError("conflict", { status: 409, body: { existing_artist: { id: 7, name: "   " } } }),
      ),
    ).toBeNull();
    expect(
      parseArtistMbidConflict(
        new ApiError("conflict", { status: 409, body: { existing_artist: { id: 7, name: 123 } } }),
      ),
    ).toBeNull();
  });
});
