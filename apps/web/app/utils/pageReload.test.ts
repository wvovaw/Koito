import { describe, expect, it, vi } from "vitest";

import { reloadPage } from "./pageReload";

describe("reloadPage", () => {
  it("reloads the page once through the provided location", () => {
    const location = { reload: vi.fn() };

    reloadPage(location);

    expect(location.reload).toHaveBeenCalledTimes(1);
  });
});
