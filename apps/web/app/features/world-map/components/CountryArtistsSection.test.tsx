import type { ComponentProps } from "react";

import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { topArtistsFixture } from "../../../../test/mocks/fixtures";
import { renderWithRouter } from "../../../../test/render";
import CountryArtistsSection from "./CountryArtistsSection";

function renderSection(overrides: Partial<ComponentProps<typeof CountryArtistsSection>> = {}) {
  const props = {
    selectedName: "United States",
    selectedCount: 2,
    search: "",
    onSearchChange: vi.fn(),
    errorMessage: null,
    artistsData: { ...topArtistsFixture, has_next_page: true },
    currentPage: 2,
    onPage: vi.fn(),
    ...overrides,
  };
  const result = renderWithRouter(() => <CountryArtistsSection {...props} />);
  return { props, ...result };
}

describe("CountryArtistsSection", () => {
  it("reports search changes and pagination from both controls", async () => {
    const { props } = renderSection();
    const user = userEvent.setup();

    expect(screen.getByRole("heading", { name: "United States — 2 artists" })).toBeInTheDocument();
    expect(screen.getByText("Fixture Artist Alpha")).toBeInTheDocument();

    const search = screen.getByLabelText("Search artists");
    fireEvent.change(search, { target: { value: "ada" } });
    expect(props.onSearchChange).toHaveBeenCalledWith("ada");

    const prevButtons = screen.getAllByRole("button", { name: "Prev" });
    const nextButtons = screen.getAllByRole("button", { name: "Next" });
    expect(prevButtons).toHaveLength(2);
    expect(nextButtons).toHaveLength(2);

    await user.click(prevButtons[0]);
    await user.click(nextButtons[1]);

    expect(props.onPage).toHaveBeenNthCalledWith(1, 1);
    expect(props.onPage).toHaveBeenNthCalledWith(2, 3);
  });

  it("shows an error and hides pagination when artist data is missing", () => {
    renderSection({ artistsData: null, errorMessage: "country failed" });

    expect(screen.getByText("Error: country failed")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Prev" })).not.toBeInTheDocument();
    expect(screen.queryByRole("list")).not.toBeInTheDocument();
  });
});
