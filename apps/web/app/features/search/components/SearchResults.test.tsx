import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRoutesStub, useParams } from "react-router";
import { describe, expect, it, vi } from "vitest";

import { searchResponseFixture } from "../../../../test/mocks/fixtures";
import { renderWithProviders } from "../../../../test/render";
import SearchResults from "./SearchResults";

function RoutePlaceholder() {
  const { kind, id } = useParams();
  return (
    <h1>
      {kind} route {id}
    </h1>
  );
}

function renderResults(selectorMode = false) {
  const onSelect = vi.fn();
  const Stub = createRoutesStub([
    {
      path: "/",
      Component: () => <SearchResults data={searchResponseFixture} onSelect={onSelect} selectorMode={selectorMode} />,
    },
    { path: "/:kind/:id", Component: RoutePlaceholder },
  ]);
  const result = renderWithProviders(<Stub initialEntries={["/"]} />);
  return { onSelect, ...result };
}

describe("SearchResults", () => {
  it("renders nothing without data", () => {
    const { container } = renderWithProviders(<SearchResults data={undefined} onSelect={vi.fn()} />);

    expect(container).toBeEmptyDOMElement();
  });

  it("toggles selection in selector mode and reports the selected or cleared result", async () => {
    const { onSelect } = renderResults(true);
    const user = userEvent.setup();

    expect(screen.getByRole("heading", { name: "Artists" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Albums" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Tracks" })).toBeInTheDocument();
    expect(screen.getByText("Fixture Album Artist")).toBeInTheDocument();
    expect(screen.getByText("Fixture Track Artist")).toBeInTheDocument();

    const albumButton = screen.getByRole("button", { name: /Fixture Album Alpha/ });
    expect(albumButton.style.border).toBe("");

    await user.click(albumButton);
    expect(onSelect).toHaveBeenCalledWith(
      expect.objectContaining({ kind: "album", id: 10, title: "Fixture Album Alpha" }),
    );
    expect(albumButton.style.border).toContain("1px solid");

    await user.click(albumButton);
    expect(onSelect).toHaveBeenLastCalledWith(null);
    expect(albumButton.style.border).toBe("");
  });

  it("renders links in normal mode and reports the clicked result", async () => {
    const { onSelect } = renderResults(false);
    const user = userEvent.setup();

    expect(screen.getByRole("heading", { name: "Artists" })).toBeInTheDocument();
    const albumLink = screen.getByRole("link", { name: /Fixture Album Alpha/ });
    expect(albumLink).toHaveAttribute("href", "/album/10");
    expect(screen.getByRole("link", { name: /Fixture Track Alpha/ })).toHaveAttribute("href", "/track/20");

    await user.click(albumLink);

    expect(onSelect).toHaveBeenCalledWith(
      expect.objectContaining({ kind: "album", id: 10, title: "Fixture Album Alpha" }),
    );
    expect(await screen.findByRole("heading", { name: "album route 10" })).toBeInTheDocument();
  });
});
