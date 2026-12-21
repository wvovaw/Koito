import { screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { createRoutesStub } from "react-router";
import { describe, expect, it } from "vitest";

import { AppProvider } from "~/shared/providers/AppProvider";

import { topArtistsFixture, topTracksFixture } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import { TopChart, type TopChartKind } from "./TopChart";

function renderTopChart(kind: TopChartKind, path: string, entry = path) {
  const Stub = createRoutesStub([{ path, Component: () => <TopChart kind={kind} /> }]);
  return renderWithProviders(
    <AppProvider>
      <Stub initialEntries={[entry]} />
    </AppProvider>,
  );
}

describe("TopChart", () => {
  it("renders top artists with the artists endpoint and title", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/artists", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(topArtistsFixture);
      }),
    );

    renderTopChart("artists", "/chart/top/artists", "/chart/top/artists?period=week");

    expect(await screen.findByText("Fixture Artist Alpha")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Top Artists" })).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].pathname).toBe("/apis/web/v1/top/artists");
    expect(requests[0].searchParams.get("period")).toBe("week");
    expect(requests[0].searchParams.get("page")).toBe("1");
  });

  it("renders top tracks with the tracks endpoint and title", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/tracks", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(topTracksFixture);
      }),
    );

    renderTopChart("tracks", "/chart/top/tracks");

    expect(await screen.findByText("Fixture Track Alpha")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Top Tracks" })).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].pathname).toBe("/apis/web/v1/top/tracks");
    expect(requests[0].searchParams.get("page")).toBe("1");
  });
});
