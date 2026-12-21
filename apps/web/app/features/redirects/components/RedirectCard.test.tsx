import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createRoutesStub } from "react-router";
import { describe, expect, it, vi } from "vitest";

import type { TrackRedirect } from "~/shared/api/client";

import RedirectCard from "./RedirectCard";

const baseRedirect: TrackRedirect = {
  id: 1,
  source_artist: "Old Artist",
  source_title: "Old Title",
  source_album: "Old Album",
  target_track_id: 42,
  target_title: "New Title",
  target_artist: "New Artist",
  target_image: {
    xs: "/image/xs/x",
    small: "/image/small/x",
    medium: "/image/medium/x",
    large: "/image/large/x",
    xl: "/image/xl/x",
  },
  origin: "manual",
  enabled: true,
  created_at: "2026-01-15T12:00:00Z",
};

interface CardProps {
  redirect: TrackRedirect;
  canEdit: boolean;
  isBusy: boolean;
  confirmingDelete: boolean;
  onToggle: (redirect: TrackRedirect) => void;
  onDelete: (redirect: TrackRedirect) => void;
}

function renderCard(overrides: Partial<CardProps> = {}) {
  const props: CardProps = {
    redirect: baseRedirect,
    canEdit: true,
    isBusy: false,
    confirmingDelete: false,
    onToggle: vi.fn(),
    onDelete: vi.fn(),
    ...overrides,
  };
  const Stub = createRoutesStub([
    { path: "/", Component: () => <RedirectCard {...props} /> },
    { path: "/track/:id", Component: () => null },
  ]);
  render(<Stub initialEntries={["/"]} />);
  return props;
}

describe("RedirectCard", () => {
  it("renders manual rule details and invokes edit callbacks", async () => {
    const props = renderCard();

    expect(screen.getByText("Scrobble received")).toBeInTheDocument();
    expect(screen.getByText("Manual rule")).toBeInTheDocument();
    expect(screen.getByText("Old Artist")).toBeInTheDocument();
    expect(screen.getByText("Old Title")).toBeInTheDocument();
    expect(screen.getByText("Album: Old Album")).toBeInTheDocument();
    expect(screen.getByText("New Artist")).toBeInTheDocument();
    expect(screen.getByText("New Title")).toBeInTheDocument();
    expect(screen.getAllByRole("link").map((link) => link.getAttribute("href"))).toEqual(["/track/42", "/track/42"]);
    expect(screen.getByRole("img", { name: "New Title" })).toHaveAttribute("src", "/image/small/x");
    expect(screen.getByText("Active")).toBeInTheDocument();
    expect(screen.getByText("Created as a manual redirect")).toBeInTheDocument();
    expect(screen.getByText(/Created .*2026/)).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("switch", { name: "Pause redirect" }));
    expect(props.onToggle).toHaveBeenCalledWith(baseRedirect);

    await user.click(screen.getByRole("button", { name: "Delete redirect" }));
    expect(props.onDelete).toHaveBeenCalledWith(baseRedirect);
  });

  it("renders merged rules with fallbacks and hides controls without edit permission", () => {
    renderCard({
      redirect: {
        ...baseRedirect,
        source_artist: "",
        source_album: undefined,
        target_image: undefined as unknown as TrackRedirect["target_image"],
        origin: "merge",
      },
      canEdit: false,
    });

    expect(screen.getByText("Any artist")).toBeInTheDocument();
    expect(screen.queryByText(/Album:/)).not.toBeInTheDocument();
    expect(screen.getByText("From merge")).toBeInTheDocument();
    expect(screen.getByText("Created when the duplicate track was merged")).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "New Title" })).toHaveAttribute("src", "/image/small/default");
    expect(screen.queryByRole("switch")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /delete redirect/i })).not.toBeInTheDocument();
  });

  it("shows paused, busy, and delete-confirmation states", async () => {
    const props = renderCard({
      redirect: { ...baseRedirect, enabled: false },
      isBusy: true,
      confirmingDelete: true,
    });

    const toggle = screen.getByRole("switch", { name: "Enable redirect" });
    expect(toggle).toHaveAttribute("aria-checked", "false");
    expect(toggle).toBeDisabled();
    expect(screen.getByText("Paused")).toBeInTheDocument();

    const deleteButton = screen.getByRole("button", { name: "Confirm delete redirect" });
    expect(deleteButton).toBeDisabled();
    expect(deleteButton).toHaveAttribute("title", "Click again to delete");
    expect(screen.getByText("Confirm")).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(toggle);
    await user.click(deleteButton);
    expect(props.onToggle).not.toHaveBeenCalled();
    expect(props.onDelete).not.toHaveBeenCalled();
  });
});
