import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { averageColor } from "~/shared/lib/color";

import useAverageGradient from "./useAverageGradient";

vi.mock("~/shared/lib/color", async (importOriginal) => {
  const actual = await importOriginal<typeof import("~/shared/lib/color")>();
  return { ...actual, averageColor: vi.fn() };
});

describe("useAverageGradient", () => {
  it("uses the theme background as fallback when there is no image", () => {
    const { result } = renderHook(() => useAverageGradient(undefined));

    expect(result.current).toBe("var(--color-bg)");
    expect(averageColor).not.toHaveBeenCalled();
  });

  it("computes the rgba color from the image average", async () => {
    vi.mocked(averageColor).mockResolvedValue([10, 20, 30]);

    const { result } = renderHook(() => useAverageGradient("/image/xs/1"));

    expect(result.current).toBe("var(--color-bg)");
    await waitFor(() => expect(result.current).toBe("rgba(10,20,30,0.2)"));
    expect(averageColor).toHaveBeenCalledWith("/image/xs/1", 1);
  });

  it("forwards amount, alpha and fallback options", async () => {
    vi.mocked(averageColor).mockResolvedValue([1, 2, 3]);

    const { result } = renderHook(() =>
      useAverageGradient("/image/xs/2", { amount: 0.5, alpha: 0.4, fallback: "red" }),
    );

    expect(result.current).toBe("red");
    await waitFor(() => expect(result.current).toBe("rgba(1,2,3,0.4)"));
    expect(averageColor).toHaveBeenCalledWith("/image/xs/2", 0.5);
  });

  it("keeps the fallback when color averaging fails", async () => {
    vi.mocked(averageColor).mockRejectedValue(new Error("image failed"));

    const { result } = renderHook(() => useAverageGradient("/image/xs/missing"));

    await waitFor(() => expect(averageColor).toHaveBeenCalledWith("/image/xs/missing", 1));
    expect(result.current).toBe("var(--color-bg)");
  });

  it("ignores a stale color result after the image changes", async () => {
    let resolveFirst!: (color: [number, number, number]) => void;
    let resolveSecond!: (color: [number, number, number]) => void;
    vi.mocked(averageColor)
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveFirst = resolve;
          }),
      )
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveSecond = resolve;
          }),
      );

    const { result, rerender } = renderHook(({ src }) => useAverageGradient(src), {
      initialProps: { src: "/image/xs/first" },
    });

    rerender({ src: "/image/xs/second" });
    await act(async () => {
      resolveSecond([2, 3, 4]);
    });
    await waitFor(() => expect(result.current).toBe("rgba(2,3,4,0.2)"));

    await act(async () => {
      resolveFirst([1, 1, 1]);
    });
    expect(result.current).toBe("rgba(2,3,4,0.2)");
  });

  it("returns the fallback while recalculating after an option change", async () => {
    let resolveUpdated!: (color: [number, number, number]) => void;
    vi.mocked(averageColor)
      .mockResolvedValueOnce([10, 20, 30])
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveUpdated = resolve;
          }),
      );

    const { result, rerender } = renderHook(({ alpha }) => useAverageGradient("/image/xs/3", { alpha }), {
      initialProps: { alpha: 0.2 },
    });

    await waitFor(() => expect(result.current).toBe("rgba(10,20,30,0.2)"));

    rerender({ alpha: 0.6 });
    expect(result.current).toBe("var(--color-bg)");

    await act(async () => {
      resolveUpdated([5, 6, 7]);
    });
    await waitFor(() => expect(result.current).toBe("rgba(5,6,7,0.6)"));
    expect(averageColor).toHaveBeenLastCalledWith("/image/xs/3", 1);
  });

  it("ignores results that resolve after unmount", async () => {
    let resolveColor!: (color: [number, number, number]) => void;
    vi.mocked(averageColor).mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveColor = resolve;
        }),
    );

    const { unmount } = renderHook(() => useAverageGradient("/image/xs/unmounted"));
    unmount();

    await act(async () => {
      resolveColor([9, 9, 9]);
    });
  });
});
