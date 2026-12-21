import { describe, expect, it } from "vitest";

import type { SearchResponse } from "~/shared/api/client";

import { albumAlpha, artistAlpha, searchResponseFixture, trackAlpha } from "../../../../test/mocks/fixtures";
import { searchResultKey, searchResultPath, selectSearchResults } from "./results";

describe("search results model", () => {
  it("selects typed artist, album, and track results with subtitles", () => {
    const results = selectSearchResults(searchResponseFixture);

    expect(results.artists).toEqual([
      {
        kind: "artist",
        id: artistAlpha.id,
        title: "Fixture Artist Alpha",
        image: artistAlpha.image.small,
        item: artistAlpha,
      },
    ]);
    expect(results.albums).toEqual([
      {
        kind: "album",
        id: albumAlpha.id,
        title: "Fixture Album Alpha",
        subtitle: "Fixture Album Artist",
        image: albumAlpha.image.small,
        item: albumAlpha,
      },
    ]);
    expect(results.tracks).toEqual([
      {
        kind: "track",
        id: trackAlpha.id,
        title: "Fixture Track Alpha",
        subtitle: "Fixture Track Artist",
        image: trackAlpha.image.small,
        item: trackAlpha,
      },
    ]);
  });

  it("handles missing data, null collections, and empty album artists", () => {
    expect(selectSearchResults(undefined)).toEqual({ artists: [], albums: [], tracks: [] });
    expect(selectSearchResults({ artists: null, albums: null, tracks: null } as unknown as SearchResponse)).toEqual({
      artists: [],
      albums: [],
      tracks: [],
    });

    const noArtists = selectSearchResults({
      artists: [],
      albums: [{ ...albumAlpha, is_various_artists: true, artists: [] }],
      tracks: [{ ...trackAlpha, artists: [] }],
    });
    expect(noArtists.albums[0].subtitle).toBe("Various Artists");
    expect(noArtists.tracks[0].subtitle).toBe("");
  });

  it("builds typed navigation paths and distinguishes result keys by kind", () => {
    const [artist] = selectSearchResults(searchResponseFixture).artists;
    const [album] = selectSearchResults(searchResponseFixture).albums;
    const [track] = selectSearchResults(searchResponseFixture).tracks;

    expect(searchResultPath(artist)).toBe("/artist/1");
    expect(searchResultPath(album)).toBe("/album/10");
    expect(searchResultPath(track)).toBe("/track/20");

    expect(searchResultKey({ kind: "artist", id: 1 })).toBe("artist:1");
    expect(searchResultKey({ kind: "album", id: 1 })).toBe("album:1");
    expect(searchResultKey({ kind: "track", id: 1 })).not.toBe(searchResultKey({ kind: "artist", id: 1 }));
  });
});
