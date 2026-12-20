import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub, type LoaderFunctionArgs } from "react-router";
import { describe, expect, it } from "vitest";

import { AppProvider } from "~/providers/AppProvider";

import { topAlbumsFixture } from "../../../test/mocks/fixtures";
import { server } from "../../../test/mocks/server";
import * as AlbumChart from "./AlbumChart";
import * as ArtistChart from "./ArtistChart";
import * as Listens from "./Listens";
import * as TrackChart from "./TrackChart";

const loaderCases = [
  { name: "albums", path: "/apis/web/v1/top/albums", route: "/chart/top/albums", loader: AlbumChart.clientLoader },
  {
    name: "artists",
    path: "/apis/web/v1/top/artists",
    route: "/chart/top/artists",
    loader: ArtistChart.clientLoader,
  },
  { name: "tracks", path: "/apis/web/v1/top/tracks", route: "/chart/top/tracks", loader: TrackChart.clientLoader },
  { name: "listens", path: "/apis/web/v1/listens", route: "/listens", loader: Listens.clientLoader },
];

function loaderArgs(url: string): LoaderFunctionArgs {
  const parsedUrl = new URL(url);
  return {
    request: new Request(url),
    url: parsedUrl,
    pattern: parsedUrl.pathname,
    params: {},
    context: {} as never,
  };
}

describe("chart clientLoaders", () => {
  it.each(loaderCases)("normalizes page and returns { data } for $name", async ({ path, route, loader }) => {
    const requestedPages: (string | null)[] = [];
    server.use(
      http.get(`*${path}`, ({ request }) => {
        const url = new URL(request.url);
        const page = Number(url.searchParams.get("page"));
        requestedPages.push(url.searchParams.get("page"));
        return HttpResponse.json({
          items: [],
          total_record_count: 0,
          has_next_page: false,
          current_page: page,
          items_per_page: 10,
        });
      }),
    );

    const call = (url: string) => loader(loaderArgs(url));

    await expect(call(`http://localhost:3000${route}`)).resolves.toEqual({
      data: expect.objectContaining({ current_page: 1 }),
    });
    await expect(call(`http://localhost:3000${route}?page=2`)).resolves.toEqual({
      data: expect.objectContaining({ current_page: 2 }),
    });
    await expect(call(`http://localhost:3000${route}?page=0`)).resolves.toEqual({
      data: expect.objectContaining({ current_page: 1 }),
    });
    await expect(call(`http://localhost:3000${route}?page=invalid`)).resolves.toEqual({
      data: expect.objectContaining({ current_page: 1 }),
    });

    expect(requestedPages).toEqual(["1", "2", "1", "1"]);
  });

  it("throws a 500 Response when the API request fails", async () => {
    server.use(http.get("*/apis/web/v1/top/albums", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    const error = await AlbumChart.clientLoader(loaderArgs("http://localhost:3000/chart/top/albums")).catch(
      (e: unknown) => e,
    );

    expect(error).toBeInstanceOf(Response);
    expect(error).toMatchObject({ status: 500 });
    await expect((error as Response).text()).resolves.toBe("Failed to load top albums");
  });
});

describe("ChartLayout pagination", () => {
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

    const Stub = createRoutesStub([
      {
        path: "/chart/top/albums",
        Component: AlbumChart.default,
        loader: AlbumChart.clientLoader,
        shouldRevalidate: AlbumChart.shouldRevalidate,
      },
    ]);

    render(
      <AppProvider>
        <Stub initialEntries={["/chart/top/albums"]} />
      </AppProvider>,
    );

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
