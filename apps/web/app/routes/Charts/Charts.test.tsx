import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it } from "vitest";

import { AppProvider } from "~/shared/providers/AppProvider";

import { topAlbumsFixture } from "../../../test/mocks/fixtures";
import { server } from "../../../test/mocks/server";
import { renderWithProviders } from "../../../test/render";
import AlbumChart from "./AlbumChart";

function renderChart(entry = "/chart/top/albums") {
  const Stub = createRoutesStub([{ path: "/chart/top/albums", Component: AlbumChart }]);
  return renderWithProviders(
    <AppProvider>
      <Stub initialEntries={[entry]} />
    </AppProvider>,
  );
}

describe("ChartLayout pagination", () => {
  it("normalizes page=0 to page=1", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/albums", ({ request }) => {
        const url = new URL(request.url);
        requests.push(url);
        return HttpResponse.json({ ...topAlbumsFixture, current_page: Number(url.searchParams.get("page")) });
      }),
    );

    renderChart("/chart/top/albums?page=0");

    expect(await screen.findByText("Fixture Album Alpha")).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].searchParams.get("page")).toBe("1");
  });

  it("shows the API error message when loading fails", async () => {
    server.use(http.get("*/apis/web/v1/top/albums", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    renderChart();

    expect(await screen.findByText(/Error:\s*boom/)).toBeInTheDocument();
  });

  it("shows the loading state until the page request resolves", async () => {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/top/albums", async () => {
        await gate;
        return HttpResponse.json(topAlbumsFixture);
      }),
    );

    renderChart();

    expect(await screen.findByText("Loading...")).toBeInTheDocument();
    expect(screen.queryByText("Fixture Album Alpha")).not.toBeInTheDocument();

    release();
    expect(await screen.findByText("Fixture Album Alpha")).toBeInTheDocument();
    expect(screen.queryByText("Loading...")).not.toBeInTheDocument();
  });

  it("renders an empty chart with both pagination directions disabled", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/albums", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json({ ...topAlbumsFixture, items: [], total_record_count: 0, has_next_page: false });
      }),
    );

    renderChart();

    await waitFor(() => expect(requests).toHaveLength(1));
    expect(screen.getByRole("heading", { name: "Top Albums" })).toBeInTheDocument();
    expect(screen.queryByText("Fixture Album Alpha")).not.toBeInTheDocument();
    expect(screen.queryByText(/Error:/)).not.toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "Prev" })[0]).toBeDisabled();
    expect(screen.getAllByRole("button", { name: "Next" })[0]).toBeDisabled();
  });

  it("navigates to the previous page and preserves active period filters", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/albums", ({ request }) => {
        const url = new URL(request.url);
        requests.push(url);
        const page = Number(url.searchParams.get("page"));
        const base = topAlbumsFixture.items[0];
        return HttpResponse.json({
          ...topAlbumsFixture,
          items: [{ ...base, item: { ...base.item, id: page * 100, title: `Album page ${page}` } }],
          current_page: page,
          has_next_page: page < 3,
          total_record_count: 3,
        });
      }),
    );

    renderChart("/chart/top/albums?period=month&year=2025&month=3&limit=50&page=2");

    expect(await screen.findByText("Album page 2")).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].searchParams.get("page")).toBe("2");
    expect(requests[0].searchParams.get("period")).toBe("month");
    expect(requests[0].searchParams.get("year")).toBe("2025");
    expect(requests[0].searchParams.get("month")).toBe("3");
    expect(requests[0].searchParams.get("limit")).toBe("50");

    const user = userEvent.setup();
    await user.click(screen.getAllByRole("button", { name: "Prev" })[0]);

    expect(await screen.findByText("Album page 1")).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(2));
    expect(requests[1].searchParams.get("page")).toBe("1");
    expect(requests[1].searchParams.get("period")).toBe("month");
    expect(requests[1].searchParams.get("year")).toBe("2025");
    expect(requests[1].searchParams.get("month")).toBe("3");
    expect(requests[1].searchParams.get("limit")).toBe("50");
    expect(screen.getAllByRole("button", { name: "Prev" })[0]).toBeDisabled();
    expect(screen.getAllByRole("button", { name: "Next" })[0]).toBeEnabled();
  });

  it("loads one page per navigation and renders the fetched page data", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/albums", ({ request }) => {
        const url = new URL(request.url);
        requests.push(url);
        const page = Number(url.searchParams.get("page"));
        const base = topAlbumsFixture.items[0];
        return HttpResponse.json({
          ...topAlbumsFixture,
          items: [{ ...base, item: { ...base.item, id: page * 100, title: `Album page ${page}` } }],
          current_page: page,
          has_next_page: page < 2,
          total_record_count: 2,
        });
      }),
    );

    renderChart();

    expect(await screen.findByText("Album page 1")).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].searchParams.get("page")).toBe("1");
    expect(screen.getAllByRole("button", { name: "Prev" })[0]).toBeDisabled();
    expect(screen.getAllByRole("button", { name: "Next" })[0]).toBeEnabled();

    const user = userEvent.setup();
    await user.click(screen.getAllByRole("button", { name: "Next" })[0]);

    expect(await screen.findByText("Album page 2")).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(2));
    expect(requests[1].searchParams.get("page")).toBe("2");
    expect(screen.queryByText("Album page 1")).not.toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "Prev" })[0]).toBeEnabled();
    expect(screen.getAllByRole("button", { name: "Next" })[0]).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "Week" }));

    expect(await screen.findByText("Album page 1")).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(3));
    expect(requests[2].searchParams.get("period")).toBe("week");
    expect(requests[2].searchParams.get("page")).toBe("1");
    expect(screen.getAllByRole("button", { name: "Prev" })[0]).toBeDisabled();
  });
});
