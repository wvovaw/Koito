import { describe, expect, it, vi } from "vitest";

vi.mock("world-atlas/countries-110m.json", () => ({
  default: { type: "Topology", objects: {} },
}));

describe("worldMap topology validation", () => {
  it("rejects an invalid world-atlas topology at import time", async () => {
    await expect(import("./worldMap")).rejects.toThrow("Invalid world-atlas topology");
  });
});
