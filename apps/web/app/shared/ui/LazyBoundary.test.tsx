import { render, screen } from "@testing-library/react";
import { lazy } from "react";
import { describe, expect, it, vi } from "vitest";

import { LazyBoundary } from "./LazyBoundary";

describe("LazyBoundary", () => {
  it("renders its children", () => {
    render(
      <LazyBoundary fallback={<span>Loading</span>}>
        <span>Content</span>
      </LazyBoundary>,
    );
    expect(screen.getByText("Content")).toBeInTheDocument();
  });

  it("shows the error fallback instead of throwing when a lazy chunk fails", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const Broken = lazy(() => Promise.reject(new Error("chunk load failed")));
    render(
      <LazyBoundary fallback={<span>Loading</span>} errorFallback={<span>Failed</span>}>
        <Broken />
      </LazyBoundary>,
    );
    expect(await screen.findByText("Failed")).toBeInTheDocument();
  });
});
