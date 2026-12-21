import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { Skeleton } from "./Skeleton";

describe("Skeleton", () => {
  it("renders an animated, hidden placeholder and supports the base tone", () => {
    const { rerender } = render(<Skeleton data-testid="skeleton" className="h-4 w-10" style={{ width: 40 }} />);

    const skeleton = screen.getByTestId("skeleton");
    expect(skeleton).toHaveAttribute("aria-hidden", "true");
    expect(skeleton).toHaveClass("animate-pulse", "rounded-(--border-radius)", "bg-secondary", "h-4", "w-10");
    expect(skeleton).toHaveStyle({ width: "40px" });

    rerender(<Skeleton data-testid="skeleton" tone="base" />);
    const baseSkeleton = screen.getByTestId("skeleton");
    expect(baseSkeleton).toHaveClass("bg");
    expect(baseSkeleton).not.toHaveClass("bg-secondary");
  });
});
