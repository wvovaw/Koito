import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { albumAlpha, missingImageFixture } from "../../../../test/mocks/fixtures";
import { renderWithRouter } from "../../../../test/render";
import AlbumDisplay from "./AlbumDisplay";

describe("AlbumDisplay", () => {
  it("links the cover and title to the album and shows the play count", () => {
    renderWithRouter(() => <AlbumDisplay album={albumAlpha} size={120} />);

    expect(screen.getByRole("img", { name: "Fixture Album Alpha" })).toHaveAttribute("src", "/image/large/album-10");
    const links = screen.getAllByRole("link");
    expect(links).toHaveLength(2);
    for (const link of links) {
      expect(link).toHaveAttribute("href", "/album/10");
    }
    expect(screen.getByText("Fixture Album Alpha")).toBeInTheDocument();
    expect(screen.getByText("30 plays")).toBeInTheDocument();
  });

  it("renders a placeholder instead of a broken image when the cover UUID is zero", () => {
    const album = {
      ...albumAlpha,
      image: missingImageFixture,
    };
    const { container } = renderWithRouter(() => <AlbumDisplay album={album} size={120} />);

    expect(container.querySelector("img")).toBeNull();
    const placeholder = screen.getByRole("img", { name: "Fixture Album Alpha" });
    expect(placeholder.tagName).toBe("DIV");
    expect(placeholder).toHaveStyle({ width: "120px", height: "120px" });
    expect(placeholder).toHaveClass("border", "border-border");
  });
});
