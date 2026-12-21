import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { topAlbumsFixture, topArtistsFixture, topTracksFixture } from "../../../../test/mocks/fixtures";
import { renderWithRouter } from "../../../../test/render";
import TopItemList, { TopItemListSkeleton } from "./TopItemList";

describe("TopItemList", () => {
  it("slices items from startIndex without mutating the input data", () => {
    const data = structuredClone(topTracksFixture);
    const originalItems = data.items.map((item) => item.item.id);

    renderWithRouter(() => (
      <TopItemList data={data} slug="/chart/top/tracks" startIndex={2} separators ranked type="track" />
    ));

    expect(screen.getByText("Fixture Track Beta")).toBeInTheDocument();
    expect(screen.queryByText("Fixture Track Alpha")).not.toBeInTheDocument();
    expect(data.items).toHaveLength(2);
    expect(data.items.map((item) => item.item.id)).toEqual(originalItems);
  });

  it.each([undefined, 0, 1])("renders every item when startIndex is %s", (startIndex) => {
    const data = structuredClone(topTracksFixture);

    renderWithRouter(() => (
      <TopItemList data={data} slug="/chart/top/tracks" startIndex={startIndex} ranked type="track" />
    ));

    expect(screen.getByText("Fixture Track Alpha")).toBeInTheDocument();
    expect(screen.getByText("Fixture Track Beta")).toBeInTheDocument();
    expect(data.items).toHaveLength(2);
  });

  it("renders ranked album rows with artist links, cover images and play counts", () => {
    renderWithRouter(() => (
      <TopItemList data={structuredClone(topAlbumsFixture)} slug="/chart/top/albums" ranked separators type="album" />
    ));

    expect(screen.getByText("Fixture Album Alpha")).toBeInTheDocument();
    expect(screen.getByText("Fixture Album Beta")).toBeInTheDocument();
    const cover = screen.getByRole("img", { name: "Fixture Album Alpha" });
    expect(cover).toHaveAttribute("src", "/image/medium/album-10");
    expect(cover).toHaveAttribute(
      "srcset",
      "/image/xs/album-10 64w, /image/small/album-10 128w, /image/medium/album-10 300w",
    );
    expect(cover).toHaveAttribute("loading", "lazy");
    expect(screen.getByText("01")).toBeInTheDocument();
    expect(screen.getByText("02")).toBeInTheDocument();
    expect(
      screen.getAllByRole("link", { name: /Fixture Album Alpha/ }).map((link) => link.getAttribute("href")),
    ).toEqual(["/album/10", "/album/10"]);
    expect(
      screen.getAllByRole("link", { name: /Fixture Album Beta/ }).map((link) => link.getAttribute("href")),
    ).toEqual(["/album/11", "/album/11"]);
    expect(screen.getByRole("link", { name: "Fixture Album Artist" })).toHaveAttribute("href", "/artist/101");
    expect(screen.getByRole("link", { name: "Fixture Album Artist Two" })).toHaveAttribute("href", "/artist/102");
    expect(screen.getByText("30 plays")).toBeInTheDocument();
    expect(screen.getByText("20 plays")).toBeInTheDocument();
  });

  it("shows Various Artists for compilation albums", () => {
    const data = structuredClone(topAlbumsFixture);
    data.items[0].item.is_various_artists = true;
    data.items[0].item.artists = [];

    renderWithRouter(() => <TopItemList data={data} slug="/chart/top/albums" ranked type="album" />);

    expect(screen.getByText("Various Artists")).toBeInTheDocument();
  });

  it("renders artist rows with artist links and play counts", () => {
    renderWithRouter(() => (
      <TopItemList data={structuredClone(topArtistsFixture)} slug="/chart/top/artists" ranked type="artist" />
    ));

    expect(screen.getByText("Fixture Artist Alpha")).toBeInTheDocument();
    expect(screen.getByText("Fixture Artist Beta")).toBeInTheDocument();
    expect(
      screen.getAllByRole("link", { name: /Fixture Artist Alpha/ }).map((link) => link.getAttribute("href")),
    ).toEqual(["/artist/1", "/artist/1"]);
    expect(
      screen.getAllByRole("link", { name: /Fixture Artist Beta/ }).map((link) => link.getAttribute("href")),
    ).toEqual(["/artist/2", "/artist/2"]);
    expect(screen.getByText("42 plays")).toBeInTheDocument();
    expect(screen.getByText("30 plays")).toBeInTheDocument();
  });

  it("renders track artist links and see more link", () => {
    const data = structuredClone(topTracksFixture);
    data.has_next_page = true;

    renderWithRouter(() => (
      <TopItemList data={data} slug="/chart/top/tracks?period=week" ranked type="track" showSeeMore />
    ));

    expect(screen.getByRole("link", { name: "Fixture Track Artist" })).toHaveAttribute("href", "/artist/201");
    expect(screen.getByRole("link", { name: "Fixture Track Artist Two" })).toHaveAttribute("href", "/artist/202");
    expect(screen.getByRole("link", { name: /see more/i })).toHaveAttribute("href", "/chart/top/tracks?period=week");
  });

  it("hides see more when there is no next page", () => {
    renderWithRouter(() => (
      <TopItemList data={structuredClone(topTracksFixture)} slug="/chart/top/tracks" ranked type="track" showSeeMore />
    ));

    expect(screen.queryByRole("link", { name: /see more/i })).not.toBeInTheDocument();
  });

  it("omits rank numbers when ranked is not enabled", () => {
    renderWithRouter(() => (
      <TopItemList data={structuredClone(topAlbumsFixture)} slug="/chart/top/albums" type="album" />
    ));

    expect(screen.getByText("Fixture Album Alpha")).toBeInTheDocument();
    expect(screen.getByText("Fixture Album Beta")).toBeInTheDocument();
    expect(screen.queryByText("01")).not.toBeInTheDocument();
    expect(screen.queryByText("02")).not.toBeInTheDocument();
  });

  it("renders the requested number of skeleton rows", () => {
    const { container } = renderWithRouter(() => <TopItemListSkeleton count={3} ranked type="track" />);

    expect(container.querySelectorAll("table")).toHaveLength(3);
  });
});
