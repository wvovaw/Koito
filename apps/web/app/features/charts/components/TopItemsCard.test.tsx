import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { albumAlpha, missingImageFixture, topAlbumsFixture, topArtistsFixture } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { renderWithRouter } from "../../../../test/render";
import { TopAlbumsCard, TopArtistsCard } from "./TopItemsCard";

describe("TopItemsCard", () => {
  it("renders the top albums card with query params, links and period picker", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/albums", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(topAlbumsFixture);
      }),
    );
    const onPeriodChange = vi.fn();
    const user = userEvent.setup();

    renderWithRouter(() => <TopAlbumsCard period="week" onPeriodChange={onPeriodChange} />);

    expect(await screen.findByText("Fixture Album Alpha")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /top albums/i })).toHaveAttribute("href", "/chart/top/albums?period=week");
    expect(screen.getByRole("link", { name: "Fixture Album Alpha" })).toHaveAttribute("href", "/album/10");
    expect(screen.getByRole("img", { name: "Fixture Album Alpha" })).toHaveAttribute("src", "/image/xl/album-10");
    expect(screen.getByRole("link", { name: "Fixture Album Artist" })).toHaveAttribute("href", "/artist/101");
    expect(
      screen.getAllByRole("link", { name: /Fixture Album Beta/ }).map((link) => link.getAttribute("href")),
    ).toEqual(["/album/11", "/album/11"]);
    expect(screen.getByText("30 plays")).toBeInTheDocument();
    expect(screen.getByText("20 plays")).toBeInTheDocument();

    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].pathname).toBe("/apis/web/v1/top/albums");
    expect(requests[0].searchParams.get("limit")).toBe("5");
    expect(requests[0].searchParams.get("period")).toBe("week");
    expect(requests[0].searchParams.get("page")).toBe("0");

    expect(screen.getByRole("button", { name: "Week" })).toHaveAttribute("aria-pressed", "true");
    await user.click(screen.getByRole("button", { name: "Month" }));
    expect(onPeriodChange).toHaveBeenCalledWith("month");
  });

  it("renders the top artists card with query params and without period picker when uncontrolled", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/artists", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(topArtistsFixture);
      }),
    );

    renderWithRouter(() => <TopArtistsCard period="month" />);

    expect(await screen.findByText("Fixture Artist Alpha")).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "Fixture Artist Alpha" })).toHaveAttribute("src", "/image/xl/artist-1");
    expect(screen.getByRole("link", { name: /top artists/i })).toHaveAttribute(
      "href",
      "/chart/top/artists?period=month",
    );
    expect(screen.getByRole("link", { name: "Fixture Artist Alpha" })).toHaveAttribute("href", "/artist/1");
    expect(
      screen.getAllByRole("link", { name: /Fixture Artist Beta/ }).map((link) => link.getAttribute("href")),
    ).toEqual(["/artist/2", "/artist/2"]);
    expect(screen.getByText("42 plays")).toBeInTheDocument();
    expect(screen.getByText("30 plays")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Week" })).not.toBeInTheDocument();

    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].pathname).toBe("/apis/web/v1/top/artists");
    expect(requests[0].searchParams.get("limit")).toBe("5");
    expect(requests[0].searchParams.get("period")).toBe("month");
    expect(requests[0].searchParams.get("page")).toBe("0");
  });

  it("renders a placeholder when the top item has no image", async () => {
    server.use(
      http.get("*/apis/web/v1/top/albums", () =>
        HttpResponse.json({
          ...topAlbumsFixture,
          items: [
            {
              item: {
                ...albumAlpha,
                image: missingImageFixture,
              },
              rank: 1,
            },
          ],
        }),
      ),
    );

    const { container } = renderWithRouter(() => <TopAlbumsCard period="week" />);

    expect(await screen.findByText("Fixture Album Alpha")).toBeInTheDocument();
    expect(container.querySelector("img")).toBeNull();
    const placeholder = screen.getByRole("img", { name: "Fixture Album Alpha" });
    expect(placeholder.tagName).toBe("DIV");
    expect(placeholder).toHaveClass("w-full", "aspect-square");
  });

  it("renders the empty state with the chart link", async () => {
    server.use(http.get("*/apis/web/v1/top/albums", () => HttpResponse.json({ ...topAlbumsFixture, items: [] })));

    renderWithRouter(() => <TopAlbumsCard period="week" />);

    expect(await screen.findByText("Nothing to show")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /top albums/i })).toHaveAttribute("href", "/chart/top/albums?period=week");
  });

  it("renders the error state", async () => {
    server.use(http.get("*/apis/web/v1/top/artists", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    renderWithRouter(() => <TopArtistsCard period="week" />);

    expect(await screen.findByText(/Error:\s*boom/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /top artists/i })).toHaveAttribute(
      "href",
      "/chart/top/artists?period=week",
    );
  });

  it("renders the loading header and period picker while the request is pending", async () => {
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

    renderWithRouter(() => <TopAlbumsCard period="week" onPeriodChange={() => {}} />);

    expect(screen.getByRole("heading", { name: /top albums/i })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Month" })).toBeInTheDocument();

    release();
    expect(await screen.findByText("Fixture Album Alpha")).toBeInTheDocument();
  });
});
