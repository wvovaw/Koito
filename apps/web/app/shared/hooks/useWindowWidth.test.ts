import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import useWindowWidth from "./useWindowWidth";

const initialWidth = window.innerWidth;

function setWindowWidth(width: number) {
  Object.defineProperty(window, "innerWidth", { configurable: true, value: width });
}

afterEach(() => {
  setWindowWidth(initialWidth);
});

describe("useWindowWidth", () => {
  it("returns the initial width, follows resize events, and cleans up its listener", () => {
    setWindowWidth(1024);
    const addListener = vi.spyOn(window, "addEventListener");
    const removeListener = vi.spyOn(window, "removeEventListener");

    const { result, unmount } = renderHook(() => useWindowWidth());
    expect(result.current).toBe(1024);

    const resizeCall = addListener.mock.calls.find(([event]) => event === "resize");
    expect(resizeCall).toBeDefined();

    act(() => {
      setWindowWidth(640);
      window.dispatchEvent(new Event("resize"));
    });
    expect(result.current).toBe(640);

    unmount();
    expect(removeListener).toHaveBeenCalledWith("resize", resizeCall?.[1]);

    act(() => {
      setWindowWidth(1280);
      window.dispatchEvent(new Event("resize"));
    });
    expect(result.current).toBe(640);
  });
});
