import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";

import { AppProvider } from "~/shared/providers/AppProvider";

import { rewindStatsFixture } from "../../test/mocks/fixtures";
import { server } from "../../test/mocks/server";
import { renderWithProviders } from "../../test/render";
import RewindPage, { parseParams } from "./RewindPage";

function fixDate(date: Date) {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(date);
}

afterEach(() => {
  vi.useRealTimers();
});

describe("parseParams", () => {
  it.each([
    { name: "June", now: new Date(2026, 5, 15, 12), expected: { month: 5, year: 2026 } },
    { name: "January", now: new Date(2026, 0, 15, 12), expected: { month: 0, year: 2025 } },
  ])("defaults to the previous month in $name", ({ now, expected }) => {
    fixDate(now);

    expect(parseParams(new URLSearchParams())).toEqual(expected);
  });

  it("parses explicit year and month", () => {
    expect(parseParams(new URLSearchParams("year=2025&month=3"))).toEqual({ year: 2025, month: 3 });
  });

  it("parses year without month", () => {
    expect(parseParams(new URLSearchParams("year=2025"))).toEqual({ year: 2025 });
  });

  it.each([
    { month: 1, expectedYear: 2026 },
    { month: 5, expectedYear: 2026 },
    { month: 6, expectedYear: 2026 },
    { month: 7, expectedYear: 2025 },
    { month: 12, expectedYear: 2025 },
  ])("infers year $expectedYear for month=$month without year", ({ month, expectedYear }) => {
    fixDate(new Date(2026, 5, 15, 12));

    expect(parseParams(new URLSearchParams(`month=${month}`))).toEqual({ year: expectedYear, month });
  });
});

function renderRewind(initialEntry: string) {
  const Stub = createRoutesStub([{ path: "/rewind", Component: RewindPage }]);
  return renderWithProviders(
    <AppProvider>
      <Stub initialEntries={[initialEntry]} />
    </AppProvider>,
  );
}

describe("RewindPage", () => {
  it.each([
    { entry: "/rewind?year=2026&month=5", expected: "Your May 2026 Rewind", search: "?year=2026&month=5" },
    { entry: "/rewind?year=2025", expected: "Your 2025 Rewind", search: "?year=2025" },
  ])("loads stats through React Query for $entry", async ({ entry, expected, search }) => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/summary", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(rewindStatsFixture);
      }),
    );

    renderRewind(entry);

    expect(await screen.findByRole("heading", { name: expected })).toBeInTheDocument();
    await waitFor(() => expect(requests).toEqual([`http://localhost:3000/apis/web/v1/summary${search}`]));
  });

  it("uses default rewind params when year and month are missing", async () => {
    fixDate(new Date(2026, 5, 15, 12));
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/summary", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(rewindStatsFixture);
      }),
    );

    renderRewind("/rewind");

    expect(await screen.findByRole("heading", { name: "Your May 2026 Rewind" })).toBeInTheDocument();
    await waitFor(() => expect(requests).toEqual(["http://localhost:3000/apis/web/v1/summary?year=2026&month=5"]));
  });

  it("shows an error instead of stats when the summary request fails", async () => {
    server.use(http.get("*/apis/web/v1/summary", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    renderRewind("/rewind?year=2026&month=5");

    expect(await screen.findByText(/Failed to load summary: boom/)).toBeInTheDocument();
  });

  it("renders rewind stats and navigates months and years", async () => {
    fixDate(new Date(2026, 5, 15, 12));
    server.use(
      http.get("*/apis/web/v1/first-activity", () =>
        HttpResponse.json({ time: new Date(2024, 0, 1, 12).toISOString() }),
      ),
    );
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/summary", ({ request }) => {
        const url = new URL(request.url);
        requests.push(url.search);
        return HttpResponse.json(rewindStatsFixture);
      }),
    );

    renderRewind("/rewind?year=2026&month=5");

    expect(await screen.findByRole("heading", { name: "Your May 2026 Rewind" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "MONTHLY" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("button", { name: "YEARLY" })).toHaveAttribute("aria-pressed", "false");

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Apr" }));
    expect(await screen.findByRole("heading", { name: "Your April 2026 Rewind" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Previous year" }));
    await user.click(screen.getByRole("button", { name: "Mar" }));
    expect(await screen.findByRole("heading", { name: "Your March 2025 Rewind" })).toBeInTheDocument();

    expect(requests).toEqual(["?year=2026&month=5", "?year=2026&month=4", "?year=2025&month=3"]);

    await user.click(screen.getByRole("button", { name: "YEARLY" }));
    expect(screen.getByRole("button", { name: "YEARLY" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("button", { name: "2025" })).toBeInTheDocument();
  });

  it("renders summary fixture stats, toggles time listened, and disables unavailable periods", async () => {
    fixDate(new Date(2026, 5, 15, 12));
    server.use(
      http.get("*/apis/web/v1/first-activity", () =>
        HttpResponse.json({ time: new Date(2024, 0, 1, 12).toISOString() }),
      ),
    );

    renderRewind("/rewind?year=2026&month=5");

    expect(await screen.findByRole("heading", { name: "Your May 2026 Rewind" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Top Artist" })).toBeInTheDocument();
    expect(screen.getByText("Fixture Artist Alpha")).toBeInTheDocument();
    expect(screen.getByText("Fixture Album Alpha")).toBeInTheDocument();
    expect(screen.getByText("Fixture Track Alpha")).toBeInTheDocument();
    expect(screen.getByText("42 plays")).toBeInTheDocument();
    expect(screen.getByText(String(rewindStatsFixture.minutes_listened))).toBeInTheDocument();
    expect(screen.getByText("Minutes")).toBeInTheDocument();
    expect(screen.getByText(String(rewindStatsFixture.plays))).toBeInTheDocument();
    expect(screen.getByText(String(rewindStatsFixture.avg_plays_per_day.toFixed(1)))).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Apr" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "May" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Jun" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Dec" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Next year" })).toBeDisabled();

    const user = userEvent.setup();
    const showTime = screen.getByLabelText("Show time listened?");
    expect(showTime).not.toBeChecked();
    await user.click(showTime);
    expect(screen.getByText("42 plays (205 minutes)")).toBeInTheDocument();
    expect(screen.getByText("25 plays (100 minutes)")).toBeInTheDocument();
    await user.click(showTime);
    expect(screen.queryByText("42 plays (205 minutes)")).not.toBeInTheDocument();
  });

  it("navigates yearly rewind to another year and switches back to a month", async () => {
    fixDate(new Date(2026, 5, 15, 12));
    server.use(
      http.get("*/apis/web/v1/first-activity", () =>
        HttpResponse.json({ time: new Date(2024, 0, 1, 12).toISOString() }),
      ),
    );
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/summary", ({ request }) => {
        requests.push(new URL(request.url).search);
        return HttpResponse.json(rewindStatsFixture);
      }),
    );

    renderRewind("/rewind?year=2025");

    expect(await screen.findByRole("heading", { name: "Your 2025 Rewind" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "YEARLY" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("button", { name: "2025" })).toBeDisabled();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "2024" }));
    expect(await screen.findByRole("heading", { name: "Your 2024 Rewind" })).toBeInTheDocument();
    await waitFor(() => expect(requests).toEqual(["?year=2025", "?year=2024"]));

    await user.click(screen.getByRole("button", { name: "MONTHLY" }));
    await user.click(screen.getByRole("button", { name: "Jan" }));
    expect(await screen.findByRole("heading", { name: "Your January 2024 Rewind" })).toBeInTheDocument();
    await waitFor(() => expect(requests).toEqual(["?year=2025", "?year=2024", "?year=2024&month=1"]));
  });

  it("shows the empty state when the summary has no top items", async () => {
    server.use(
      http.get("*/apis/web/v1/summary", () =>
        HttpResponse.json({ ...rewindStatsFixture, top_artists: [], top_albums: [], top_tracks: [] }),
      ),
    );

    renderRewind("/rewind?year=2026&month=5");

    expect(await screen.findByText("Not enough data exists to create a Rewind for this period :(")).toBeInTheDocument();
  });
});
