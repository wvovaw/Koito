import { screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { server } from "../../test/mocks/server";
import { renderWithProviders } from "../../test/render";
import AllTimeStats, { AllTimeStatsSkeleton } from "./AllTimeStats";

describe("AllTimeStats", () => {
  it("renders skeleton placeholders", () => {
    renderWithProviders(<AllTimeStatsSkeleton />);

    expect(screen.getByRole("heading", { name: /all time stats/i })).toBeInTheDocument();
  });

  it("renders the API error message", async () => {
    server.use(http.get("*/apis/web/v1/stats", () => HttpResponse.json({ error: "stats failed" }, { status: 500 })));

    renderWithProviders(<AllTimeStats />);

    expect(await screen.findByText(/Error:\s*stats failed/)).toBeInTheDocument();
  });
});
