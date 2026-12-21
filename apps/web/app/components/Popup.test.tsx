import { act, fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import Popup from "./Popup";

type ChangeListener = (event: MediaQueryListEvent) => void;

function mockMatchMedia(initialMatches: boolean) {
  const listeners: ChangeListener[] = [];
  const mql = {
    matches: initialMatches,
    media: "(min-width: 640px)",
    onchange: null,
    addEventListener: vi.fn((type: string, listener: ChangeListener) => {
      if (type === "change") listeners.push(listener);
    }),
    removeEventListener: vi.fn((type: string, listener: ChangeListener) => {
      if (type !== "change") return;
      const index = listeners.indexOf(listener);
      if (index >= 0) listeners.splice(index, 1);
    }),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  };
  const matchMedia = vi.spyOn(window, "matchMedia").mockReturnValue(mql as unknown as MediaQueryList);

  return {
    mql,
    matchMedia,
    emit: (matches: boolean) => {
      act(() => {
        for (const listener of listeners) listener({ matches } as MediaQueryListEvent);
      });
    },
  };
}

describe("Popup", () => {
  it("renders the tooltip on hover and positions it at the right offset", () => {
    mockMatchMedia(true);
    const { container } = render(
      <Popup position="right" space={10} inner={<span>Tooltip content</span>}>
        <button type="button">Target</button>
      </Popup>,
    );

    const root = container.firstElementChild;
    const tooltip = screen.getByText("Tooltip content").parentElement;
    expect(tooltip).toHaveClass("opacity-0", "pointer-events-none");
    expect(tooltip).toHaveStyle({ left: "80px" });

    fireEvent.mouseEnter(root!);
    expect(tooltip).toHaveClass("opacity-100");
    expect(tooltip).not.toHaveClass("pointer-events-none");

    fireEvent.mouseLeave(root!);
    expect(tooltip).toHaveClass("opacity-0");
  });

  it("supports top positioning, media query changes, and cleans up its listener", () => {
    const { emit, mql, matchMedia } = mockMatchMedia(true);
    const { container, unmount } = render(
      <Popup position="top" space={5} inner={<span>Top tooltip</span>}>
        <button type="button">Target</button>
      </Popup>,
    );

    const tooltip = screen.getByText("Top tooltip").parentElement;
    expect(tooltip).toHaveClass("top-5");

    emit(false);
    expect(screen.queryByText("Top tooltip")).not.toBeInTheDocument();

    emit(true);
    expect(screen.getByText("Top tooltip")).toBeInTheDocument();

    const listener = mql.addEventListener.mock.calls[0]?.[1];
    unmount();
    expect(mql.removeEventListener).toHaveBeenCalledWith("change", listener);
    expect(matchMedia).toHaveBeenCalledWith("(min-width: 640px)");
    expect(container).toBeDefined();
  });
});
