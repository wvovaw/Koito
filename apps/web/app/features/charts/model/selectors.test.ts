import { describe, expect, it } from "vitest";

import type { ImageList } from "~/shared/api/client";

import { getFirstItemImage, type PaginatedData } from "./selectors";

const image: ImageList = {
  xs: "/xs.png",
  small: "/small.png",
  medium: "/medium.png",
  large: "/large.png",
  xl: "/xl.png",
};

function dataWithFirstItem(firstItem: unknown): PaginatedData<unknown> {
  return {
    items: [firstItem],
    total_record_count: 1,
    items_per_page: 1,
    has_next_page: false,
    current_page: 1,
  };
}

describe("chart selectors", () => {
  it("returns the image of a ranked item", () => {
    expect(getFirstItemImage(dataWithFirstItem({ item: { image }, rank: 1 }))).toEqual(image);
  });

  it("returns the image of a listen track", () => {
    expect(getFirstItemImage(dataWithFirstItem({ track: { image } }))).toEqual(image);
  });

  it("returns undefined for empty or malformed data", () => {
    expect(getFirstItemImage({ ...dataWithFirstItem(undefined), items: [] })).toBeUndefined();
    expect(getFirstItemImage(dataWithFirstItem(null))).toBeUndefined();
    expect(getFirstItemImage(dataWithFirstItem({ item: { image: null }, rank: 1 }))).toBeUndefined();
    expect(getFirstItemImage(dataWithFirstItem({ track: {} }))).toBeUndefined();
  });
});
