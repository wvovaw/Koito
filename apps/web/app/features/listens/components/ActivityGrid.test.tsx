import { screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { afterEach, describe, expect, it, vi } from "vitest";

import { listenActivityFixture } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import ActivityGrid from "./ActivityGrid";

function fixDate(date: Date) {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(date);
}

afterEach(() => {
  vi.useRealTimers();
});

describe("ActivityGrid", () => {
  it("requests daily activity with filters and renders the grid summary", async () => {
    fixDate(new Date(2026, 11, 21, 12));
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/listen-activity", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(listenActivityFixture);
      }),
    );

    renderWithProviders(<ActivityGrid artistId={11} albumId={22} trackId={33} month={4} year={2026} />);

    expect(await screen.findByRole("group", { name: "Listening activity over the last 36 weeks" })).toBeInTheDocument();
    expect(screen.getByText(/Streak ·/)).toHaveTextContent("Streak · 17");
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].pathname).toBe("/apis/web/v1/listen-activity");
    expect(requests[0].searchParams.get("step")).toBe("day");
    expect(requests[0].searchParams.get("range")).toBe("252");
    expect(requests[0].searchParams.get("month")).toBe("4");
    expect(requests[0].searchParams.get("year")).toBe("2026");
    expect(requests[0].searchParams.get("artist_id")).toBe("11");
    expect(requests[0].searchParams.get("album_id")).toBe("22");
    expect(requests[0].searchParams.get("track_id")).toBe("33");
  });

  it("renders the API error message when activity loading fails", async () => {
    fixDate(new Date(2026, 11, 21, 12));
    server.use(http.get("*/apis/web/v1/listen-activity", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    renderWithProviders(<ActivityGrid />);

    expect(await screen.findByText(/Error:\s*boom/)).toBeInTheDocument();
  });
});
