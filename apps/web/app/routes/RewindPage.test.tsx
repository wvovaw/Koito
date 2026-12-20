import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub, type LoaderFunctionArgs } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";

import { AppProvider } from "~/providers/AppProvider";

import { rewindStatsFixture } from "../../test/mocks/fixtures";
import { server } from "../../test/mocks/server";
import RewindPage, { clientLoader, parseParams } from "./RewindPage";

function fixDate(date: Date) {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(date);
}

function loaderArgs(url: string): LoaderFunctionArgs {
  const parsedUrl = new URL(url);
  return {
    request: new Request(parsedUrl),
    url: parsedUrl,
    pattern: parsedUrl.pathname,
    params: {},
    context: {} as never,
  };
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

describe("RewindPage clientLoader", () => {
  it("loads stats with explicit year and month from the summary URL", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/summary", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(rewindStatsFixture);
      }),
    );

    const result = await clientLoader(loaderArgs("http://localhost:3000/rewind?year=2026&month=5"));

    expect(requests).toEqual(["http://localhost:3000/apis/web/v1/summary?year=2026&month=5"]);
    expect(result).toEqual({ stats: { ...rewindStatsFixture, title: "Your May 2026 Rewind" } });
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

    const result = await clientLoader(loaderArgs("http://localhost:3000/rewind"));

    expect(requests).toEqual(["http://localhost:3000/apis/web/v1/summary?year=2026&month=5"]);
    expect(result.stats.title).toBe("Your May 2026 Rewind");
  });

  it("omits month when only year is provided", async () => {
    const requests: string[] = [];
    server.use(
      http.get("*/apis/web/v1/summary", ({ request }) => {
        requests.push(request.url);
        return HttpResponse.json(rewindStatsFixture);
      }),
    );

    const result = await clientLoader(loaderArgs("http://localhost:3000/rewind?year=2025"));

    expect(requests).toEqual(["http://localhost:3000/apis/web/v1/summary?year=2025"]);
    expect(result.stats.title).toBe("Your  2025 Rewind");
  });

  it("throws a 500 Response when the summary request returns an error", async () => {
    server.use(http.get("*/apis/web/v1/summary", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    const error = await clientLoader(loaderArgs("http://localhost:3000/rewind?year=2026&month=5")).catch(
      (e: unknown) => e,
    );

    expect(error).toBeInstanceOf(Response);
    expect(error).toMatchObject({ status: 500 });
    await expect((error as Response).text()).resolves.toBe("Failed to load summary");
  });

  it("throws a 500 Response when the summary request fails on the network", async () => {
    server.use(http.get("*/apis/web/v1/summary", () => HttpResponse.error()));

    const error = await clientLoader(loaderArgs("http://localhost:3000/rewind?year=2026&month=5")).catch(
      (e: unknown) => e,
    );

    expect(error).toBeInstanceOf(Response);
    expect(error).toMatchObject({ status: 500 });
    await expect((error as Response).text()).resolves.toBe("Failed to load summary");
  });
});

describe("RewindPage", () => {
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

    const Stub = createRoutesStub([{ path: "/rewind", Component: RewindPage, loader: clientLoader }]);
    render(
      <AppProvider>
        <Stub initialEntries={["/rewind?year=2026&month=5"]} />
      </AppProvider>,
    );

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
});
