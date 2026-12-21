import { describe, expect, it } from "vitest";

import { albumAlpha, artistAlpha, searchResponseFixture, trackAlpha } from "../../../../test/mocks/fixtures";
import {
  cleanAlbumMergeResults,
  cleanArtistMergeResults,
  cleanTrackMergeResults,
  getMediaImageDropTarget,
  getMusicBrainzUrl,
} from "./selectors";

describe("media selectors", () => {
  it.each([
    ["Artist", 11, "artist"],
    ["Album", 22, "album"],
    ["Track", 33, "album"],
  ] as const)("maps %s image drop target to %s", (type, id, itemType) => {
    expect(getMediaImageDropTarget(type, id)).toEqual({ itemType, id });
  });

  it("builds MusicBrainz resource URLs", () => {
    expect(getMusicBrainzUrl("Artist", "artist-mbid")).toBe("https://musicbrainz.org/artist/artist-mbid");
    expect(getMusicBrainzUrl("Album", "album-mbid")).toBe("https://musicbrainz.org/album/album-mbid");
    expect(getMusicBrainzUrl("Track", "track-mbid")).toBe("https://musicbrainz.org/track/track-mbid");
  });

  it("cleans album merge results without mutating the response", () => {
    const input = {
      ...searchResponseFixture,
      albums: [...searchResponseFixture.albums, { ...albumAlpha, id: 999, title: "Removed Album" }],
    };

    const result = cleanAlbumMergeResults(input as typeof searchResponseFixture, 10);

    expect(result.artists).toEqual([]);
    expect(result.tracks).toEqual([]);
    expect(result.albums.map((album) => album.id)).toEqual([999]);
    expect(input.albums.map((album) => album.id)).toEqual([10, 999]);
  });

  it("cleans artist merge results without mutating the response", () => {
    const input = {
      ...searchResponseFixture,
      artists: [...searchResponseFixture.artists, { ...artistAlpha, id: 999, name: "Removed Artist" }],
    };

    const result = cleanArtistMergeResults(input as typeof searchResponseFixture, 1);

    expect(result.artists.map((artist) => artist.id)).toEqual([999]);
    expect(result.albums).toEqual([]);
    expect(result.tracks).toEqual([]);
    expect(input.artists.map((artist) => artist.id)).toEqual([1, 999]);
  });

  it("cleans track merge results without mutating the response", () => {
    const input = {
      ...searchResponseFixture,
      tracks: [...searchResponseFixture.tracks, { ...trackAlpha, id: 999, title: "Removed Track" }],
    };

    const result = cleanTrackMergeResults(input as typeof searchResponseFixture, 20);

    expect(result.tracks.map((track) => track.id)).toEqual([999]);
    expect(result.albums).toEqual([]);
    expect(result.artists).toEqual([]);
    expect(input.tracks.map((track) => track.id)).toEqual([20, 999]);
  });
});
