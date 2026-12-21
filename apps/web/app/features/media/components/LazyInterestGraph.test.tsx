import { screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import LazyInterestGraph from "./LazyInterestGraph";

vi.mock("~/features/theme", () => ({
  useTheme: () => ({ theme: { primary: "#123456" } }),
}));

describe("LazyInterestGraph", () => {
  it("shows a skeleton fallback while loading and renders the graph module afterwards", async () => {
    server.use(
      http.get("*/apis/web/v1/artist/:id/interest", () =>
        HttpResponse.json({ error: "interest failed" }, { status: 500 }),
      ),
    );

    const { container } = renderWithProviders(<LazyInterestGraph type="artist" id={7} buckets={8} />);

    expect(container.querySelector(".animate-pulse")).toBeInTheDocument();

    expect(await screen.findByText(/Error:\s*interest failed/, undefined, { timeout: 5000 })).toBeInTheDocument();
    expect(container.querySelector(".animate-pulse")).not.toBeInTheDocument();
  }, 10_000);
});
