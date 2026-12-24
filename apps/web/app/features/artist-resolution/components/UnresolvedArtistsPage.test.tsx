import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub, useLocation } from "react-router";
import { describe, expect, it, vi } from "vitest";

import type { Artist, ImageList, PaginatedArtistsResponse } from "~/shared/api/client";

import { server } from "../../../../test/mocks/server";
import { renderWithProviders } from "../../../../test/render";
import { UnresolvedArtistsPage } from "./UnresolvedArtistsPage";

const image = (name: string): ImageList => ({
  xs: `/image/xs/${name}`,
  small: `/image/small/${name}`,
  medium: `/image/medium/${name}`,
  large: `/image/large/${name}`,
  xl: `/image/xl/${name}`,
});

function artist(id: number, name: string, overrides: Partial<Artist> = {}): Artist {
  return {
    id,
    name,
    aliases: [],
    image: image(`artist-${id}`),
    listen_count: 100,
    musicbrainz_id: null,
    time_listened: 3600,
    first_listen: 1704067200,
    all_time_rank: id,
    resolution_status: "needs_review",
    ...overrides,
  };
}

const kanye = artist(101, "Kanye West", {
  listen_count: 14820,
  musicbrainz_id: "b3c8a0c5-6f0d-4d3f-9a2e-1d4c7e8f9a10",
  resolution_reason: "no_country",
});

const placebo = artist(102, "Placebo", {
  listen_count: 9675,
  resolution_reason: "ambiguous",
});

const poshlaja = artist(104, "Poshlaja Molli", {
  listen_count: 5210,
  resolution_reason: "not_found",
});

const legacy = artist(103, "Legacy Artist", {
  listen_count: 100,
  country: "US",
  resolution_status: undefined,
  resolution_reason: undefined,
});

function pageResponse(items: Artist[], overrides: Partial<PaginatedArtistsResponse> = {}): PaginatedArtistsResponse {
  return {
    items: items.map((item, index) => ({ item, rank: index + 1 })),
    total_record_count: items.length,
    items_per_page: 20,
    has_next_page: false,
    current_page: 1,
    ...overrides,
  };
}

function PageHost() {
  const location = useLocation();
  return (
    <>
      <UnresolvedArtistsPage />
      <output data-testid="search">{location.search}</output>
    </>
  );
}

function renderPage(entry = "/artists/unresolved") {
  const Stub = createRoutesStub([
    { path: "/artists/unresolved", Component: PageHost },
    { path: "/artist/:id", Component: () => null },
  ]);
  return renderWithProviders(<Stub initialEntries={[entry]} />);
}

function locationParams() {
  return new URLSearchParams(screen.getByTestId("search").textContent ?? "");
}

describe("UnresolvedArtistsPage", () => {
  it("loads unresolved artists with filters from the URL and renders compact dossiers", async () => {
    const requests: URL[] = [];
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", async ({ request }) => {
        requests.push(new URL(request.url));
        await gate;
        return HttpResponse.json(pageResponse([kanye, placebo, poshlaja, legacy]));
      }),
    );

    renderPage("/artists/unresolved?q=kanye&reason=no_country&page=2");

    expect(screen.getByRole("heading", { name: "Unknown artists" })).toBeInTheDocument();
    expect(screen.getByLabelText("Search artists by name")).toHaveValue("kanye");
    expect(screen.getByRole("button", { name: "No country" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByLabelText("Loading artists")).toBeInTheDocument();

    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].pathname).toBe("/apis/web/v1/artists/unresolved");
    expect(requests[0].searchParams.get("q")).toBe("kanye");
    expect(requests[0].searchParams.get("reason")).toBe("no_country");
    expect(requests[0].searchParams.get("page")).toBe("2");
    expect(requests[0].searchParams.get("limit")).toBe("20");

    release();
    expect(await screen.findByRole("link", { name: "Kanye West" })).toBeInTheDocument();
    expect(screen.getByText("4 artists")).toBeInTheDocument();

    const cards = screen.getAllByRole("article");
    expect(cards).toHaveLength(4);

    const firstCard = cards[0];
    expect(within(firstCard).getByText("14,820")).toBeInTheDocument();
    expect(within(firstCard).getByText("No country")).toBeInTheDocument();
    expect(within(firstCard).getByText("b3c8a0c5…")).toBeInTheDocument();
    expect(within(firstCard).getByRole("link", { name: "Kanye West" })).toHaveAttribute("href", "/artist/101");
    expect(within(firstCard).getByRole("link", { name: "Search Kanye West on MusicBrainz" })).toHaveAttribute(
      "href",
      "https://musicbrainz.org/search?query=Kanye%20West&type=artist&method=indexed",
    );

    expect(within(cards[1]).getByText("Ambiguous match")).toBeInTheDocument();
    expect(within(cards[2]).getByText("Not found")).toBeInTheDocument();
    expect(within(cards[2]).getByText("Poshlaja Molli")).toBeInTheDocument();
    expect(within(cards[3]).getByText("Needs review")).toBeInTheDocument();
    expect(within(cards[3]).getByText("United States")).toBeInTheDocument();
    expect(within(cards[3]).queryByTitle(/MusicBrainz ID:/)).not.toBeInTheDocument();
  });

  it("debounces search into the URL and updates reason filters while resetting page", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(pageResponse([kanye, placebo]));
      }),
    );

    renderPage("/artists/unresolved?page=2&reason=ambiguous");

    expect(await screen.findByRole("link", { name: "Kanye West" })).toBeInTheDocument();
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0].searchParams.get("reason")).toBe("ambiguous");
    expect(requests[0].searchParams.get("page")).toBe("2");

    const user = userEvent.setup();
    const input = screen.getByLabelText("Search artists by name");
    fireEvent.change(input, { target: { value: "kanye" } });

    await waitFor(() => expect(locationParams().get("q")).toBe("kanye"), { timeout: 2000 });
    await waitFor(() => expect(requests).toHaveLength(2), { timeout: 2000 });
    expect(requests[1].searchParams.get("q")).toBe("kanye");
    expect(requests[1].searchParams.get("reason")).toBe("ambiguous");
    expect(requests[1].searchParams.get("page")).toBe("1");
    expect(requests[1].searchParams.get("limit")).toBe("20");

    await user.click(screen.getByRole("button", { name: "No country" }));
    await waitFor(() => expect(locationParams().get("reason")).toBe("no_country"));
    await waitFor(() => expect(requests).toHaveLength(3));
    expect(requests[2].searchParams.get("q")).toBe("kanye");
    expect(requests[2].searchParams.get("reason")).toBe("no_country");
    expect(requests[2].searchParams.get("page")).toBe("1");

    await user.click(screen.getByRole("button", { name: "All" }));
    await waitFor(() => expect(locationParams().get("reason")).toBeNull());
    await waitFor(() => expect(requests).toHaveLength(4));
    expect(requests[3].searchParams.get("reason")).toBeNull();

    fireEvent.change(screen.getByLabelText("Search artists by name"), { target: { value: "" } });
    await waitFor(() => expect(locationParams().get("q")).toBeNull(), { timeout: 2000 });
    await waitFor(() => expect(requests).toHaveLength(5), { timeout: 2000 });
    expect(requests[4].searchParams.get("q")).toBeNull();
  });

  it("paginates through the URL", async () => {
    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", ({ request }) => {
        const url = new URL(request.url);
        requests.push(url);
        const page = Number(url.searchParams.get("page"));
        return HttpResponse.json(
          pageResponse([placebo], {
            current_page: page,
            total_record_count: 1,
            has_next_page: page < 2,
          }),
        );
      }),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Placebo" })).toBeInTheDocument();
    expect(screen.getByText("1 artist")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Prev" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Next" })).toBeEnabled();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Next" }));

    await waitFor(() => expect(requests).toHaveLength(2));
    expect(requests[1].searchParams.get("page")).toBe("2");
    expect(locationParams().get("page")).toBe("2");
    await waitFor(() => expect(screen.getByRole("button", { name: "Next" })).toBeDisabled());
    expect(screen.getByRole("button", { name: "Prev" })).toBeEnabled();

    await user.click(screen.getByRole("button", { name: "Prev" }));
    await waitFor(() => expect(requests).toHaveLength(3));
    expect(requests[2].searchParams.get("page")).toBe("1");
    expect(locationParams().get("page")).toBe("1");
  });

  it("shows the empty state without filters and the filtered empty state with clear action", async () => {
    server.use(http.get("*/apis/web/v1/artists/unresolved", () => HttpResponse.json(pageResponse([]))));

    const { unmount } = renderPage();
    expect(await screen.findByText("No unknown artists")).toBeInTheDocument();
    expect(screen.getByText("Every artist has a MusicBrainz ID and country.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Clear filters" })).not.toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Pagination" })).not.toBeInTheDocument();
    unmount();

    const requests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", ({ request }) => {
        requests.push(new URL(request.url));
        return HttpResponse.json(pageResponse([]));
      }),
    );

    renderPage("/artists/unresolved?q=zzz&reason=not_found&page=2");
    expect(await screen.findByText("No artists match these filters.")).toBeInTheDocument();
    expect(screen.getByText("Try a different name or reason.")).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Clear filters" }));

    await waitFor(() => expect(locationParams().toString()).toBe(""));
    await waitFor(() => expect(requests).toHaveLength(2));
    expect(requests[1].searchParams.get("q")).toBeNull();
    expect(requests[1].searchParams.get("reason")).toBeNull();
    expect(requests[1].searchParams.get("page")).toBe("1");
    expect(screen.getByLabelText("Search artists by name")).toHaveValue("");
    expect(screen.getByRole("button", { name: "All" })).toHaveAttribute("aria-pressed", "true");
  });

  it("shows a load error and retries", async () => {
    let requests = 0;
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => {
        requests += 1;
        if (requests === 1) {
          return HttpResponse.json({ error: "unresolved down" }, { status: 500 });
        }
        return HttpResponse.json(pageResponse([kanye]));
      }),
    );

    renderPage();
    expect(await screen.findByText("Error: unresolved down")).toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Retry" }));

    expect(await screen.findByRole("link", { name: "Kanye West" })).toBeInTheDocument();
    expect(requests).toBe(2);
  });

  it("expands dossiers with reason details, MBID data and client-side validation", async () => {
    let patchRequests = 0;
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () =>
        HttpResponse.json(pageResponse([kanye, placebo, poshlaja, legacy])),
      ),
      http.patch("*/apis/web/v1/artist/:id", () => {
        patchRequests += 1;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Kanye West" })).toBeInTheDocument();
    const cards = screen.getAllByRole("article");
    const user = userEvent.setup();

    const reviewKanye = within(cards[0]).getByRole("button", { name: "Review" });
    expect(reviewKanye).toHaveAttribute("aria-expanded", "false");
    await user.click(reviewKanye);

    expect(within(cards[0]).getByRole("button", { name: "Close" })).toHaveAttribute("aria-expanded", "true");
    expect(within(cards[0]).getByText("Why it needs review")).toBeInTheDocument();
    expect(within(cards[0]).getByText("MusicBrainz has no country for this artist.")).toBeInTheDocument();
    expect(within(cards[0]).getByText("b3c8a0c5-6f0d-4d3f-9a2e-1d4c7e8f9a10")).toBeInTheDocument();
    expect(within(cards[0]).getByRole("link", { name: "Open artist page" })).toHaveAttribute("href", "/artist/101");
    expect(within(cards[0]).getByRole("link", { name: /Search on MusicBrainz/ })).toHaveAttribute(
      "href",
      "https://musicbrainz.org/search?query=Kanye%20West&type=artist&method=indexed",
    );
    expect(within(cards[0]).getByLabelText("MusicBrainz ID for Kanye West")).toHaveValue(
      "b3c8a0c5-6f0d-4d3f-9a2e-1d4c7e8f9a10",
    );

    await user.click(within(cards[0]).getByRole("button", { name: "Close" }));
    expect(within(cards[0]).getByRole("button", { name: "Review" })).toHaveAttribute("aria-expanded", "false");
    expect(within(cards[0]).queryByLabelText("MusicBrainz ID for Kanye West")).not.toBeInTheDocument();

    await user.click(within(cards[1]).getByRole("button", { name: "Review" }));
    expect(
      within(cards[1]).getByText(
        "MusicBrainz has more than one possible match, or the matching artist is already assigned to another artist. Pick the right artist and paste its MusicBrainz ID.",
      ),
    ).toBeInTheDocument();
    expect(within(cards[1]).getByText("No MusicBrainz ID set")).toBeInTheDocument();
    const placeboInput = within(cards[1]).getByLabelText("MusicBrainz ID for Placebo");
    expect(placeboInput).toHaveValue("");

    await user.click(within(cards[1]).getByRole("button", { name: "Save MBID" }));
    expect(within(cards[1]).getByRole("alert")).toHaveTextContent("Enter a MusicBrainz ID");

    await user.type(placeboInput, "not-a-uuid");
    expect(within(cards[1]).queryByRole("alert")).not.toBeInTheDocument();
    await user.click(within(cards[1]).getByRole("button", { name: "Save MBID" }));
    expect(within(cards[1]).getByRole("alert")).toHaveTextContent("Enter a valid MusicBrainz ID (UUID)");
    expect(patchRequests).toBe(0);

    await user.click(within(cards[2]).getByRole("button", { name: "Review" }));
    expect(within(cards[2]).getByText("No exact-name match on MusicBrainz.")).toBeInTheDocument();
    await user.click(within(cards[2]).getByRole("button", { name: "Close" }));

    await user.click(within(cards[3]).getByRole("button", { name: "Review" }));
    expect(within(cards[3]).getByText("This artist still needs a MusicBrainz ID or country.")).toBeInTheDocument();
  });

  it("labels pending background resolution separately from manual review", async () => {
    const primus = artist(105, "Primus", {
      listen_count: 550,
      musicbrainz_id: "84dc4f23-c0b8-4fe1-bbca-a3993ddc8fc2",
      resolution_status: "pending",
    });
    const legacyCountry = artist(106, "Legacy Country", {
      country: "US",
      resolution_status: "pending",
    });
    const searching = artist(107, "Searching Artist", {
      resolution_status: "pending",
    });
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () =>
        HttpResponse.json(pageResponse([primus, legacyCountry, searching])),
      ),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Primus" })).toBeInTheDocument();
    const cards = screen.getAllByRole("article");
    for (const card of cards) {
      expect(within(card).getByText("Pending")).toBeInTheDocument();
      expect(within(card).queryByText("Needs review")).not.toBeInTheDocument();
    }
    expect(screen.queryByText("Needs review")).not.toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(within(cards[0]).getByRole("button", { name: "Review" }));
    expect(
      within(cards[0]).getByText(
        "MusicBrainz ID saved; waiting for the background lookup to fetch this artist's country.",
      ),
    ).toBeInTheDocument();

    await user.click(within(cards[1]).getByRole("button", { name: "Review" }));
    expect(
      within(cards[1]).getByText(
        "Country is set; waiting for the background lookup to find this artist's MusicBrainz ID.",
      ),
    ).toBeInTheDocument();

    await user.click(within(cards[2]).getByRole("button", { name: "Review" }));
    expect(
      within(cards[2]).getByText("Waiting for the background lookup to search MusicBrainz for this artist."),
    ).toBeInTheDocument();
  });

  it("saves a valid MBID, invalidates queries and refreshes the list", async () => {
    let items = [placebo, poshlaja];
    let patchBody: unknown;
    let patchPath = "";
    let getRequests = 0;
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => {
        getRequests += 1;
        return HttpResponse.json(pageResponse(items));
      }),
      http.patch("*/apis/web/v1/artist/:id", async ({ request }) => {
        patchPath = new URL(request.url).pathname;
        patchBody = await request.json();
        await gate;
        items = items.filter((item) => item.id !== placebo.id);
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const { queryClient } = renderPage();
    expect(await screen.findByRole("link", { name: "Placebo" })).toBeInTheDocument();
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
    const user = userEvent.setup();

    const card = screen.getAllByRole("article")[0];
    await user.click(within(card).getByRole("button", { name: "Review" }));
    const input = within(card).getByLabelText("MusicBrainz ID for Placebo");
    fireEvent.change(input, { target: { value: "  AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE  " } });
    await user.click(within(card).getByRole("button", { name: "Save MBID" }));

    await waitFor(() => expect(patchBody).toEqual({ mbid: "AAAAAAAA-BBBB-CCCC-DDDD-EEEEEEEEEEEE" }));
    expect(patchPath).toBe("/apis/web/v1/artist/102");
    expect(within(card).getByRole("button", { name: "Saving…" })).toBeDisabled();
    expect(within(card).getByLabelText("MusicBrainz ID for Placebo")).toBeDisabled();

    release();
    expect(await screen.findByText("Saved MusicBrainz ID for Placebo.")).toBeInTheDocument();
    await waitFor(() => expect(getRequests).toBe(2));
    await waitFor(() => expect(screen.queryByRole("link", { name: "Placebo" })).not.toBeInTheDocument());
    expect(screen.getByRole("link", { name: "Poshlaja Molli" })).toBeInTheDocument();
    expect(screen.queryByText("Set MusicBrainz ID")).not.toBeInTheDocument();
    await waitFor(() => {
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["unresolved-artists"] });
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["artist-countries"] });
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["artist", 102] });
    });
  });

  it.each([
    { status: 400, error: "musicbrainz artist not found" },
    { status: 404, error: "artist not found" },
    { status: 409, error: "musicbrainz id already in use" },
    { status: 500, error: "failed to update artist" },
  ])("shows the PATCH error for status $status", async ({ status, error }) => {
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => HttpResponse.json(pageResponse([placebo]))),
      http.patch("*/apis/web/v1/artist/:id", () => HttpResponse.json({ error }, { status })),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Placebo" })).toBeInTheDocument();
    const user = userEvent.setup();

    const card = screen.getAllByRole("article")[0];
    await user.click(within(card).getByRole("button", { name: "Review" }));
    await user.type(within(card).getByLabelText("MusicBrainz ID for Placebo"), "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee");
    await user.click(within(card).getByRole("button", { name: "Save MBID" }));

    expect(await within(card).findByRole("alert")).toHaveTextContent(error);
    expect(within(card).getByRole("button", { name: "Save MBID" })).toBeEnabled();
    expect(within(card).getByRole("link", { name: "Placebo" })).toBeInTheDocument();
  });

  it("shows a network error when saving an MBID fails to reach the server", async () => {
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => HttpResponse.json(pageResponse([placebo]))),
      http.patch("*/apis/web/v1/artist/:id", () => HttpResponse.error()),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Placebo" })).toBeInTheDocument();
    const user = userEvent.setup();

    const card = screen.getAllByRole("article")[0];
    await user.click(within(card).getByRole("button", { name: "Review" }));
    await user.type(within(card).getByLabelText("MusicBrainz ID for Placebo"), "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee");
    await user.click(within(card).getByRole("button", { name: "Save MBID" }));

    expect(await within(card).findByRole("alert")).toHaveTextContent(/Network error/);
  });
});
