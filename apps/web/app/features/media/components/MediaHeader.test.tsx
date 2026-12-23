import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRoutesStub } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { ImageList } from "~/shared/api/client";

import { missingImageFixture } from "../../../../test/mocks/fixtures";
import { renderWithProviders } from "../../../../test/render";
import { MediaHeader } from "./MediaHeader";

const { mockState } = vi.hoisted(() => ({
  mockState: {
    user: null as { id: number; username: string; role: string } | null,
  },
}));

vi.mock("~/shared/providers/AppProvider", () => ({ useAppContext: () => ({ user: mockState.user }) }));
vi.mock("./MediaModals", () => ({
  MediaModals: ({ activeModal }: { activeModal: string | null }) => <div data-testid="active-modal">{activeModal}</div>,
}));

const image: ImageList = {
  xs: "xs.jpg",
  small: "small.jpg",
  medium: "medium.jpg",
  large: "large.jpg",
  xl: "xl.jpg",
};

beforeEach(() => {
  mockState.user = null;
});

function renderHeader(type: "Artist" | "Album", musicbrainzId: string | null, headerImage: ImageList = image) {
  const Stub = createRoutesStub([
    {
      path: "/",
      Component: () => (
        <MediaHeader
          type={type}
          title="Fixture"
          img={headerImage}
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
  it("shows an outline MusicBrainz indicator with an accessible tooltip for guests", async () => {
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

  it("opens the edit modal when clicking the missing-MBID button", async () => {
    mockState.user = { id: 1, username: "admin", role: "admin" };
    renderHeader("Artist", null);

    const button = screen.getByRole("button", { name: "MusicBrainz ID not set" });

    await userEvent.setup().click(button);

    expect(await screen.findByTestId("active-modal")).toHaveTextContent("edit");
  });

  it.each(["{Enter}", " "])("opens the edit modal with the keyboard using %s", async (key) => {
    mockState.user = { id: 1, username: "admin", role: "admin" };
    renderHeader("Artist", null);

    const user = userEvent.setup();
    await user.tab();
    const button = screen.getByRole("button", { name: "MusicBrainz ID not set" });
    expect(button).toHaveFocus();

    await user.keyboard(key);

    expect(await screen.findByTestId("active-modal")).toHaveTextContent("edit");
  });

  it("keeps the filled MusicBrainz link and hides the missing-MBID state when the MBID is known", () => {
    renderHeader("Artist", "mbid-1");

    const link = screen.getByRole("link", { name: "View on MusicBrainz" });
    expect(link).toHaveAttribute("href", "https://musicbrainz.org/artist/mbid-1");
    expect(link.querySelector("svg")).toHaveAttribute("fill", "var(--color-fg)");
    expect(link.querySelector("svg")).not.toHaveAttribute("stroke");
    expect(screen.queryByRole("img", { name: "MusicBrainz ID not set" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "MusicBrainz ID not set" })).not.toBeInTheDocument();
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });

  it("does not show the missing-MBID indicator for other media types", () => {
    renderHeader("Album", null);

    expect(screen.queryByRole("img", { name: "MusicBrainz ID not set" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "MusicBrainz ID not set" })).not.toBeInTheDocument();
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });
});

describe("MediaHeader image", () => {
  it("renders the cover image for a real UUID", () => {
    const { container } = renderHeader("Album", null);

    const img = container.querySelector("img");
    expect(img).toHaveAttribute("src", "large.jpg");
    expect(img).toHaveAttribute("alt", "Fixture");
  });

  it("renders an accessible placeholder instead of a broken image for the zero UUID", () => {
    const { container } = renderHeader("Album", null, missingImageFixture);

    expect(container.querySelector("img")).toBeNull();
    const placeholder = screen.getByRole("img", { name: "Fixture" });
    expect(placeholder.tagName).toBe("DIV");
    expect(placeholder).toHaveClass("border", "border-border", "aspect-square");
  });
});
