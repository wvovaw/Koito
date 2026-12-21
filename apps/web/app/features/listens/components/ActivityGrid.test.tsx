import { fireEvent, screen, waitFor } from "@testing-library/react";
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
  it("requests daily activity without unset filters and renders the grid summary", async () => {
    fixDate(new Date(2026, 11, 21, 12));
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/listen-activity", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(listenActivityFixture);
      }),
    );

    renderWithProviders(<ActivityGrid />);

    expect(await screen.findByRole("group", { name: "Listening activity over the last 36 weeks" })).toBeInTheDocument();
    expect(screen.getByText(/Streak ·/)).toHaveTextContent("Streak · 17");
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].pathname).toBe("/apis/web/v1/listen-activity");
    expect(requests[0].searchParams.get("step")).toBe("day");
    expect(requests[0].searchParams.get("range")).toBe("252");
    for (const key of ["month", "year", "artist_id", "album_id", "track_id"]) {
      expect(requests[0].searchParams.has(key)).toBe(false);
    }
  });

  it("omits explicitly zero-valued filters", async () => {
    fixDate(new Date(2026, 11, 21, 12));
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/listen-activity", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(listenActivityFixture);
      }),
    );

    renderWithProviders(<ActivityGrid month={0} year={0} artistId={0} albumId={0} trackId={0} />);

    expect(await screen.findByRole("group", { name: "Listening activity over the last 36 weeks" })).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].searchParams.get("step")).toBe("day");
    expect(requests[0].searchParams.get("range")).toBe("252");
    for (const key of ["month", "year", "artist_id", "album_id", "track_id"]) {
      expect(requests[0].searchParams.has(key)).toBe(false);
    }
  });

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

  it("shows tooltips on focus, hover, click and keyboard navigation, and clears them on blur/escape", async () => {
    fixDate(new Date(2026, 11, 21, 12));
    renderWithProviders(<ActivityGrid />);

    const group = await screen.findByRole("group", { name: "Listening activity over the last 36 weeks" });
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();

    fireEvent.focus(group);
    const initialTooltip = await screen.findByRole("tooltip");
    expect(initialTooltip).toHaveTextContent(/plays?/);
    const initialText = initialTooltip.textContent;

    fireEvent.keyDown(group, { key: "Enter" });
    fireEvent.keyDown(group, { key: "ArrowLeft" });
    await waitFor(() => expect(screen.getByRole("tooltip").textContent).not.toBe(initialText));

    const cells = document.querySelectorAll<HTMLElement>("[data-activity-index]");
    expect(cells.length).toBeGreaterThan(7);

    fireEvent.click(cells[0]);
    expect(screen.getByRole("tooltip")).toBeInTheDocument();
    fireEvent.keyDown(group, { key: "ArrowLeft" });
    fireEvent.keyDown(group, { key: "ArrowUp" });
    fireEvent.click(cells[6]);
    fireEvent.keyDown(group, { key: "ArrowDown" });
    fireEvent.keyDown(group, { key: "ArrowRight" });
    fireEvent.keyDown(group, { key: "ArrowLeft" });
    expect(screen.getByRole("tooltip")).toBeInTheDocument();

    fireEvent.keyDown(group, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("tooltip")).not.toBeInTheDocument());

    fireEvent.mouseEnter(cells[1]);
    expect(screen.getByRole("tooltip")).toBeInTheDocument();
    fireEvent.mouseLeave(group);
    await waitFor(() => expect(screen.queryByRole("tooltip")).not.toBeInTheDocument());

    fireEvent.focus(group);
    expect(screen.getByRole("tooltip")).toBeInTheDocument();
    fireEvent.blur(group);
    await waitFor(() => expect(screen.queryByRole("tooltip")).not.toBeInTheDocument());
  });
});
