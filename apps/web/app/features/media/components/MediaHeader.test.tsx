import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRoutesStub } from "react-router";
import { describe, expect, it, vi } from "vitest";

import type { ImageList } from "~/shared/api/client";

import { renderWithProviders } from "../../../../test/render";
import { MediaHeader } from "./MediaHeader";

vi.mock("~/shared/providers/AppProvider", () => ({ useAppContext: () => ({ user: null }) }));

const image: ImageList = {
  xs: "xs.jpg",
  small: "small.jpg",
  medium: "medium.jpg",
  large: "large.jpg",
  xl: "xl.jpg",
};

function renderHeader(type: "Artist" | "Album", musicbrainzId: string | null) {
  const Stub = createRoutesStub([
    {
      path: "/",
      Component: () => (
        <MediaHeader
          type={type}
          title="Fixture"
          img={image}
          id={10}
          rank={0}
          musicbrainzId={musicbrainzId}
          listenCount={10}
          timeListened={3600}
          firstListen={1704067200}
          imgItemId={10}
          mergeFunc={vi.fn()}
          mergeCleanerFunc={(results) => results}
          subContent={null}
        />
      ),
    },
  ]);
  return renderWithProviders(<Stub initialEntries={["/"]} />);
}

describe("MediaHeader MusicBrainz action", () => {
  it("shows an outline MusicBrainz icon with an accessible tooltip for artists without an MBID", async () => {
    renderHeader("Artist", null);

    expect(screen.queryByRole("link", { name: "View on MusicBrainz" })).not.toBeInTheDocument();
    const indicator = screen.getByRole("img", { name: "MusicBrainz ID not set" });
    const svg = indicator.querySelector("svg");
    expect(svg).toHaveAttribute("fill", "none");
    expect(svg).toHaveAttribute("stroke", "var(--color-fg)");
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();

    const user = userEvent.setup();
    await user.tab();

    expect(indicator).toHaveFocus();
    const tooltip = screen.getByRole("tooltip");
    expect(tooltip).toHaveTextContent("MusicBrainz ID not set");
    expect(indicator).toHaveAttribute("aria-describedby", tooltip.id);

    fireEvent.mouseLeave(indicator);
    fireEvent.blur(indicator);
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();

    fireEvent.mouseEnter(indicator);
    expect(screen.getByRole("tooltip")).toHaveTextContent("MusicBrainz ID not set");
    fireEvent.mouseLeave(indicator);
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });

  it("keeps the filled MusicBrainz link and hides the missing-MBID state when the MBID is known", () => {
    renderHeader("Artist", "mbid-1");

    const link = screen.getByRole("link", { name: "View on MusicBrainz" });
    expect(link).toHaveAttribute("href", "https://musicbrainz.org/artist/mbid-1");
    expect(link.querySelector("svg")).toHaveAttribute("fill", "var(--color-fg)");
    expect(link.querySelector("svg")).not.toHaveAttribute("stroke");
    expect(screen.queryByRole("img", { name: "MusicBrainz ID not set" })).not.toBeInTheDocument();
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });

  it("does not show the missing-MBID indicator for other media types", () => {
    renderHeader("Album", null);

    expect(screen.queryByRole("img", { name: "MusicBrainz ID not set" })).not.toBeInTheDocument();
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });
});
