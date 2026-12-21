import { screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import ArtistAlbums from "~/features/media/components/ArtistAlbums";
import InterestGraph from "~/features/media/components/InterestGraph";
import { AppProvider } from "~/shared/providers/AppProvider";
import { ThemeProvider } from "~/shared/providers/ThemeProvider";

import { topAlbumsFixture, topArtistsFixture } from "../../test/mocks/fixtures";
import { server } from "../../test/mocks/server";
import { renderWithProviders, renderWithRouter } from "../../test/render";
import TopArtistsCard from "./TopArtistsCard";

describe("migrated React Query reads", () => {
  it("ArtistAlbums loads albums through the typed client with preserved query params", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/albums", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(topAlbumsFixture);
      }),
    );

    renderWithRouter(() => <ArtistAlbums artistId={1} name="Fixture Artist" period="all_time" />);

    expect(await screen.findByText("Fixture Album Alpha")).toBeInTheDocument();
    expect(screen.getByText("Fixture Album Beta")).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].pathname).toBe("/apis/web/v1/top/albums");
    expect(requests[0].searchParams.get("period")).toBe("all_time");
    expect(requests[0].searchParams.get("limit")).toBe("99");
    expect(requests[0].searchParams.get("artist_id")).toBe("1");
  });

  it("renders the API error message when a migrated read fails", async () => {
    server.use(http.get("*/apis/web/v1/top/albums", () => HttpResponse.json({ error: "boom" }, { status: 500 })));

    renderWithRouter(() => <ArtistAlbums artistId={1} name="Fixture Artist" period="all_time" />);

    expect(await screen.findByText(/Error:\s*boom/)).toBeInTheDocument();
  });

  it("TopArtistsCard requests the top artists with preserved query params", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/top/artists", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(topArtistsFixture);
      }),
    );

    renderWithRouter(() => <TopArtistsCard period="week" />);

    expect(await screen.findByText("Fixture Artist Alpha")).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].searchParams.get("limit")).toBe("5");
    expect(requests[0].searchParams.get("period")).toBe("week");
    expect(requests[0].searchParams.get("page")).toBe("0");
  });

  it.each(["artist", "album", "track"] as const)(
    "InterestGraph requests /%s/{id}/interest with buckets and renders errors",
    async (type) => {
      const requests: URL[] = [];
      server.use(
        http.get(`*/apis/web/v1/${type}/:id/interest`, ({ request }) => {
          requests.push(new URL(request.url));
          return HttpResponse.json({ error: "interest failed" }, { status: 500 });
        }),
      );

      renderWithProviders(
        <AppProvider>
          <ThemeProvider>
            <InterestGraph type={type} id={7} buckets={8} />
          </ThemeProvider>
        </AppProvider>,
      );

      expect(await screen.findByText(/Error:\s*interest failed/)).toBeInTheDocument();
      await waitFor(() => expect(requests).toHaveLength(1));
      expect(requests[0].pathname).toBe(`/apis/web/v1/${type}/7/interest`);
      expect(requests[0].searchParams.get("buckets")).toBe("8");
    },
  );
});
