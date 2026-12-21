import { waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it, vi } from "vitest";

import type { Artist as ArtistData } from "~/shared/api/client";

import { server } from "../../../test/mocks/server";
import { renderWithProviders } from "../../../test/render";
import Artist from "./Artist";

const { layoutProps } = vi.hoisted(() => ({ layoutProps: vi.fn() }));

vi.mock("~/features/media/components/MediaLayout", () => ({
  default: (props: { title: string }) => {
    layoutProps(props);
    return null;
  },
}));
vi.mock("~/features/media/components/ArtistAlbums", () => ({ default: () => null }));
vi.mock("~/features/listens", () => ({ LastPlayed: () => null, ActivityGrid: () => null }));
vi.mock("~/features/charts", () => ({ TopTracks: () => null }));

const artistFixture: ArtistData = {
  id: 1,
  name: "Fixture Artist",
  image: {
    xs: "/image/xs/1",
    small: "/image/small/1",
    medium: "/image/medium/1",
    large: "/image/large/1",
    xl: "/image/xl/1",
  },
  aliases: ["Fixture Alias", "Fixture Artist"],
  listen_count: 10,
  musicbrainz_id: "",
  time_listened: 3600,
  first_listen: 1704067200,
  is_primary: true,
  all_time_rank: 1,
};

describe("Artist route", () => {
  it("renders without mutating aliases from query data", async () => {
    server.use(http.get("*/apis/web/v1/artist/1", () => HttpResponse.json(artistFixture)));
    const Stub = createRoutesStub([{ path: "/artist/:id", Component: Artist }]);

    renderWithProviders(<Stub initialEntries={["/artist/1"]} />);

    await waitFor(() => expect(layoutProps).toHaveBeenCalled());
    expect(layoutProps.mock.calls.at(-1)?.[0]).toMatchObject({ title: "Fixture Artist" });
    expect(artistFixture.aliases).toEqual(["Fixture Alias", "Fixture Artist"]);
    expect(artistFixture.aliases).toHaveLength(2);
  });
});
