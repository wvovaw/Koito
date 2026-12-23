import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { zeroImageId } from "../../../test/mocks/fixtures";
import Image, { hasImage, ImagePlaceholder } from "./Image";

const realSrc = "/image/123e4567-e89b-12d3-a456-426614174000/300x300.webp";
const zeroSrc = `/image/${zeroImageId}/300x300.webp`;

describe("hasImage", () => {
  it("accepts real URLs and rejects empty or zero-UUID URLs", () => {
    expect(hasImage(realSrc)).toBe(true);
    expect(hasImage(zeroSrc)).toBe(false);
    expect(hasImage("")).toBe(false);
    expect(hasImage(undefined)).toBe(false);
    expect(hasImage(null)).toBe(false);
  });
});

describe("Image", () => {
  it("renders an img for a real image URL", () => {
    render(<Image src={realSrc} size={64} alt="Cover" />);

    const img = screen.getByRole("img", { name: "Cover" });
    expect(img.tagName).toBe("IMG");
    expect(img).toHaveAttribute("src", realSrc);
    expect(img).toHaveStyle({ width: "64px", height: "64px" });
  });

  it.each([
    ["zero UUID", zeroSrc],
    ["empty URL", ""],
  ])("renders an accessible placeholder for a %s", (_label, src) => {
    const { container } = render(<Image src={src} size={64} alt="Cover" />);

    expect(container.querySelector("img")).toBeNull();
    const placeholder = screen.getByRole("img", { name: "Cover" });
    expect(placeholder.tagName).toBe("DIV");
    expect(placeholder).toHaveStyle({ width: "64px", height: "64px" });
    expect(placeholder).toHaveClass("border", "border-border", "rounded-base");
  });
});

describe("ImagePlaceholder", () => {
  it("renders without explicit dimensions when sized by className", () => {
    render(<ImagePlaceholder alt="Cover" className="w-[280px] aspect-square" />);

    const placeholder = screen.getByRole("img", { name: "Cover" });
    expect(placeholder).toHaveClass("w-[280px]", "aspect-square");
    expect(placeholder.style.width).toBe("");
  });
});
