import { QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { createRoutesStub } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";

import { createTestQueryClient } from "../../../test/render";
import Sidebar from "./Sidebar";

vi.mock("~/shared/providers/AppProvider", () => ({
  useAppContext: () => ({ updateAvailable: false }),
}));

afterEach(() => {
  vi.useRealTimers();
});

function renderSidebar() {
  const queryClient = createTestQueryClient();
  const prefetch = vi.spyOn(queryClient, "prefetchQuery").mockResolvedValue(undefined as never);
  const Stub = createRoutesStub([{ path: "/", Component: Sidebar }]);
  render(
    <QueryClientProvider client={queryClient}>
      <Stub initialEntries={["/"]} />
    </QueryClientProvider>,
  );
  return { prefetch };
}

describe("Sidebar prefetch", () => {
  it("prefetches route data on hover intent and skips quick passes", () => {
    vi.useFakeTimers();
    const { prefetch } = renderSidebar();

    fireEvent.mouseEnter(screen.getByRole("link", { name: "Redirects" }));
    act(() => vi.advanceTimersByTime(100));
    expect(prefetch).toHaveBeenCalledWith(expect.objectContaining({ queryKey: ["redirects"] }));

    prefetch.mockClear();
    fireEvent.mouseEnter(screen.getByRole("link", { name: "World map" }));
    fireEvent.mouseLeave(screen.getByRole("link", { name: "World map" }));
    act(() => vi.advanceTimersByTime(200));
    expect(prefetch).not.toHaveBeenCalled();

    fireEvent.focus(screen.getByRole("link", { name: "World map" }));
    act(() => vi.advanceTimersByTime(100));
    expect(prefetch).toHaveBeenCalledWith(expect.objectContaining({ queryKey: ["artist-countries", ""] }));

    prefetch.mockClear();
    expect(screen.getByRole("link", { name: "Unknown artists" })).toHaveAttribute("href", "/artists/unresolved");
    fireEvent.mouseEnter(screen.getByRole("link", { name: "Unknown artists" }));
    act(() => vi.advanceTimersByTime(100));
    expect(prefetch).toHaveBeenCalledWith(
      expect.objectContaining({
        queryKey: ["unresolved-artists", { q: "", reason: "all", page: 1, limit: 20 }],
      }),
    );

    prefetch.mockClear();
    fireEvent.mouseEnter(screen.getByRole("link", { name: "Rewind" }));
    act(() => vi.advanceTimersByTime(100));
    expect(prefetch).toHaveBeenCalledWith(expect.objectContaining({ queryKey: expect.arrayContaining(["summary"]) }));
  });
});
