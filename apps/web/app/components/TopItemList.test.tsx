import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { topTracksFixture } from "../../test/mocks/fixtures";
import { renderWithRouter } from "../../test/render";
import TopItemList from "./TopItemList";

describe("TopItemList", () => {
  it("slices items from startIndex without mutating the input data", () => {
    const data = structuredClone(topTracksFixture);
    const originalItems = data.items.map((item) => item.item.id);

    renderWithRouter(() => (
      <TopItemList data={data} slug="/chart/top/tracks" startIndex={2} separators ranked type="track" />
    ));

    expect(screen.getByText("Fixture Track Beta")).toBeInTheDocument();
    expect(screen.queryByText("Fixture Track Alpha")).not.toBeInTheDocument();
    expect(data.items).toHaveLength(2);
    expect(data.items.map((item) => item.item.id)).toEqual(originalItems);
  });

  it.each([undefined, 0, 1])("renders every item when startIndex is %s", (startIndex) => {
    const data = structuredClone(topTracksFixture);

    renderWithRouter(() => (
      <TopItemList data={data} slug="/chart/top/tracks" startIndex={startIndex} ranked type="track" />
    ));

    expect(screen.getByText("Fixture Track Alpha")).toBeInTheDocument();
    expect(screen.getByText("Fixture Track Beta")).toBeInTheDocument();
    expect(data.items).toHaveLength(2);
  });
});
