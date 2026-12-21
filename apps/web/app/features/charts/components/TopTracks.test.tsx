import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { topTracksFixture } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { renderWithRouter } from "../../../../test/render";
import { TopTracks } from "./TopTracks";

describe("TopTracks", () => {
  it("requests filtered top tracks and renders links, ranks and see more", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/tracks", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json({ ...topTracksFixture, has_next_page: true });
      }),
    );
    const onPeriodChange = vi.fn();
    const user = userEvent.setup();

    renderWithRouter(() => (
      <TopTracks
        limit={8}
        period="all_time"
        artistId={1}
        albumId={2}
        showSeeMore
        className="w-full"
        onPeriodChange={onPeriodChange}
      />
    ));

    expect(await screen.findByText("Fixture Track Alpha")).toBeInTheDocument();
    expect(screen.getByText("Fixture Track Beta")).toBeInTheDocument();
    expect(screen.getByText("01")).toBeInTheDocument();
    expect(screen.getByText("02")).toBeInTheDocument();
    expect(
      screen.getAllByRole("link", { name: /Fixture Track Alpha/ }).map((link) => link.getAttribute("href")),
    ).toEqual(["/track/20", "/track/20"]);
    expect(screen.getByText("25 plays")).toBeInTheDocument();
    expect(screen.getByText("15 plays")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /top tracks/i })).toHaveAttribute(
      "href",
      "/chart/top/tracks?period=all_time&artist_id=1&album_id=2",
    );
    expect(screen.getByRole("link", { name: /see more/i })).toHaveAttribute(
      "href",
      "/chart/top/tracks?period=all_time&limit=100&artist_id=1&album_id=2",
    );

    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].pathname).toBe("/apis/web/v1/top/tracks");
    expect(requests[0].searchParams.get("limit")).toBe("8");
    expect(requests[0].searchParams.get("period")).toBe("all_time");
    expect(requests[0].searchParams.get("artist_id")).toBe("1");
    expect(requests[0].searchParams.get("album_id")).toBe("2");
    expect(requests[0].searchParams.get("page")).toBe("0");

    await user.click(screen.getByRole("button", { name: "Month" }));
    expect(onPeriodChange).toHaveBeenCalledWith("month");
  });

  it("hides see more when showSeeMore is not enabled", async () => {
    server.use(
      http.get("*/apis/web/v1/top/tracks", () => HttpResponse.json({ ...topTracksFixture, has_next_page: true })),
    );

    renderWithRouter(() => <TopTracks limit={5} period="week" />);

    expect(await screen.findByText("Fixture Track Alpha")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /see more/i })).not.toBeInTheDocument();
  });

  it("renders the empty state with the chart link", async () => {
    server.use(http.get("*/apis/web/v1/top/tracks", () => HttpResponse.json({ ...topTracksFixture, items: [] })));

    renderWithRouter(() => <TopTracks limit={5} period="week" artistId={1} />);

    expect(await screen.findByText("Nothing to show")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /top tracks/i })).toHaveAttribute(
      "href",
      "/chart/top/tracks?period=week&artist_id=1",
    );
  });

  it("renders the loading header and skeleton rows while the request is pending", async () => {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/top/tracks", async () => {
        await gate;
        return HttpResponse.json(topTracksFixture);
      }),
    );

    const { container } = renderWithRouter(() => <TopTracks limit={3} period="week" className="w-full" />);

    expect(screen.getByRole("heading", { name: /top tracks/i })).toBeInTheDocument();
    expect(container.querySelectorAll("table")).toHaveLength(3);
    expect(screen.queryByText("Nothing to show")).not.toBeInTheDocument();

    release();
    expect(await screen.findByText("Fixture Track Alpha")).toBeInTheDocument();
  });

  it("renders the error state", async () => {
    server.use(http.get("*/apis/web/v1/top/tracks", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    renderWithRouter(() => <TopTracks limit={5} period="week" />);

    expect(await screen.findByText(/Error:\s*boom/)).toBeInTheDocument();
  });
});
