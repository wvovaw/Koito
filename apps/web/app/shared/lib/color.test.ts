import { average } from "color.js";
import { describe, expect, it, vi } from "vitest";

import { averageColor, easedFadeGradient, toRgba } from "./color";

describe("averageColor", () => {
  it("returns the averaged rgb color with amount 1 by default", async () => {
    vi.mocked(average).mockResolvedValueOnce([10, 20, 30]);

    await expect(averageColor("/image/xs/1")).resolves.toEqual([10, 20, 30]);
    expect(average).toHaveBeenCalledWith("/image/xs/1", { amount: 1 });
  });

  it("propagates average failures to the caller", async () => {
    vi.mocked(average).mockRejectedValueOnce(new Error("image failed to load"));

    await expect(averageColor("/image/xs/missing")).rejects.toThrow("image failed to load");
  });

  it("rejects unexpected color formats", async () => {
    vi.mocked(average).mockResolvedValueOnce("#ffffff");

    await expect(averageColor("/image/xs/hex")).rejects.toThrow("Unexpected average color format");
  });
});

describe("toRgba", () => {
  it("formats the gradient color used by media and chart layouts", () => {
    expect(toRgba([10, 20, 30])).toBe("rgba(10,20,30,0.2)");
  });
});

describe("easedFadeGradient", () => {
  it("fades into the secondary background", () => {
    expect(easedFadeGradient).toContain("linear-gradient(to top");
    expect(easedFadeGradient).toContain("var(--color-bg-secondary)");
    expect(easedFadeGradient).toContain("transparent 65%");
  });
});
