import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createRoutesStub, useLocation } from "react-router";
import { describe, expect, it, vi } from "vitest";

import type {
  Artist,
  ArtistResolutionCandidate,
  ArtistResolutionCandidatesResponse,
  ImageList,
  PaginatedArtistsResponse,
} from "~/shared/api/client";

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

const poshlayaExisting = { id: 201, name: "Пошлая Молли" };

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

function candidate(overrides: Partial<ArtistResolutionCandidate> = {}): ArtistResolutionCandidate {
  return {
    musicbrainz_id: "c7bee23e-f9bb-4dee-b1e3-5d49f81cde11",
    name: "Placebo",
    disambiguation: "UK alternative rock band",
    country: "GB",
    area: "United Kingdom",
    type: "Group",
    gender: null,
    begin_date: "1994",
    end_date: null,
    ended: false,
    score: 100,
    aliases: [],
    ...overrides,
  };
}

function candidatesResponse(
  candidates: ArtistResolutionCandidate[],
  fetched_at: number | null = 1760000000,
): ArtistResolutionCandidatesResponse {
  return { candidates, fetched_at };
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
        "MusicBrainz has more than one possible match, or the matching artist is already assigned to another artist. Choose the right candidate below or paste its MusicBrainz ID manually.",
      ),
    ).toBeInTheDocument();
    expect(within(cards[1]).getByText("No MusicBrainz ID set")).toBeInTheDocument();
    const manualSummary = within(cards[1]).getByText("Paste MusicBrainz ID manually");
    await user.click(manualSummary);
    expect(manualSummary.closest("details")).toHaveAttribute("open");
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

  it("offers to merge the duplicate artist when the MBID belongs to an existing artist", async () => {
    let items = [poshlaja];
    let mergePath = "";
    let mergeBody: unknown;
    let releaseMerge!: () => void;
    const mergeGate = new Promise<void>((resolve) => {
      releaseMerge = resolve;
    });
    let getRequests = 0;
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => {
        getRequests += 1;
        return HttpResponse.json(pageResponse(items));
      }),
      http.patch("*/apis/web/v1/artist/:id", () =>
        HttpResponse.json(
          { error: "musicbrainz id already in use", existing_artist: poshlayaExisting },
          { status: 409 },
        ),
      ),
      http.post("*/apis/web/v1/artist/:id/merge", async ({ request }) => {
        mergePath = new URL(request.url).pathname;
        mergeBody = await request.json();
        await mergeGate;
        items = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const { queryClient } = renderPage();
    expect(await screen.findByRole("link", { name: "Poshlaja Molli" })).toBeInTheDocument();
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
    const user = userEvent.setup();

    const card = screen.getAllByRole("article")[0];
    await user.click(within(card).getByRole("button", { name: "Review" }));
    await user.type(
      within(card).getByLabelText("MusicBrainz ID for Poshlaja Molli"),
      "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
    );
    await user.click(within(card).getByRole("button", { name: "Save MBID" }));

    expect(await within(card).findByText(/This MusicBrainz ID already belongs to/)).toBeInTheDocument();
    expect(within(card).getByRole("link", { name: "Пошлая Молли" })).toHaveAttribute("href", "/artist/201");
    expect(
      within(card).getByText(
        "Choose which artist to keep. The other artist is merged into it and added as an alias; albums, tracks, plays, and credits are preserved.",
      ),
    ).toBeInTheDocument();
    expect(
      within(card).getByText("Existing artist. Keep it and merge Poshlaja Molli into it as an alias."),
    ).toBeInTheDocument();
    expect(
      within(card).getByText(
        "Current artist. Keep it, move the MusicBrainz ID and data from Пошлая Молли into it, and add Пошлая Молли as an alias.",
      ),
    ).toBeInTheDocument();

    const mergeButton = within(card).getByRole("button", {
      name: "Keep Пошлая Молли & merge Poshlaja Molli",
    });
    await user.click(mergeButton);

    await waitFor(() => expect(mergeBody).toEqual({ merge_from_id: 104, replace_image: false, transfer_mbid: false }));
    expect(mergePath).toBe("/apis/web/v1/artist/201/merge");
    expect(within(card).getByRole("button", { name: "Merging…" })).toBeDisabled();
    expect(within(card).getByRole("button", { name: "No, keep separate" })).toBeDisabled();

    releaseMerge();
    expect(await screen.findByText("Merged Poshlaja Molli into Пошлая Молли.")).toBeInTheDocument();
    await waitFor(() => expect(getRequests).toBe(2));
    expect(screen.queryByRole("link", { name: "Poshlaja Molli" })).not.toBeInTheDocument();
    await waitFor(() => expect(invalidateSpy).toHaveBeenCalledWith());
  });

  it("keeps the duplicate artist when the user declines the merge prompt", async () => {
    let mergeRequests = 0;
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => HttpResponse.json(pageResponse([poshlaja]))),
      http.patch("*/apis/web/v1/artist/:id", () =>
        HttpResponse.json(
          { error: "musicbrainz id already in use", existing_artist: poshlayaExisting },
          { status: 409 },
        ),
      ),
      http.post("*/apis/web/v1/artist/:id/merge", () => {
        mergeRequests += 1;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Poshlaja Molli" })).toBeInTheDocument();
    const user = userEvent.setup();

    const card = screen.getAllByRole("article")[0];
    await user.click(within(card).getByRole("button", { name: "Review" }));
    await user.type(
      within(card).getByLabelText("MusicBrainz ID for Poshlaja Molli"),
      "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
    );
    await user.click(within(card).getByRole("button", { name: "Save MBID" }));
    expect(await within(card).findByRole("button", { name: "No, keep separate" })).toBeInTheDocument();

    await user.click(within(card).getByRole("button", { name: "No, keep separate" }));

    expect(within(card).getByRole("alert")).toHaveTextContent(
      "MusicBrainz ID was not saved. It already belongs to Пошлая Молли.",
    );
    expect(within(card).getByRole("link", { name: "Пошлая Молли" })).toHaveAttribute("href", "/artist/201");
    expect(within(card).queryByRole("button", { name: /Keep .* & merge/ })).not.toBeInTheDocument();
    expect(mergeRequests).toBe(0);
    expect(within(card).getByRole("link", { name: "Poshlaja Molli" })).toBeInTheDocument();
  });

  it("shows merge errors and keeps the conflict prompt available", async () => {
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => HttpResponse.json(pageResponse([poshlaja]))),
      http.patch("*/apis/web/v1/artist/:id", () =>
        HttpResponse.json(
          { error: "musicbrainz id already in use", existing_artist: poshlayaExisting },
          { status: 409 },
        ),
      ),
      http.post("*/apis/web/v1/artist/:id/merge", () => HttpResponse.json({ error: "merge failed" }, { status: 500 })),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Poshlaja Molli" })).toBeInTheDocument();
    const user = userEvent.setup();

    const card = screen.getAllByRole("article")[0];
    await user.click(within(card).getByRole("button", { name: "Review" }));
    await user.type(
      within(card).getByLabelText("MusicBrainz ID for Poshlaja Molli"),
      "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
    );
    await user.click(within(card).getByRole("button", { name: "Save MBID" }));
    const mergeButton = await within(card).findByRole("button", {
      name: "Keep Пошлая Молли & merge Poshlaja Molli",
    });

    await user.click(mergeButton);

    expect(await within(card).findByRole("alert")).toHaveTextContent("merge failed");
    expect(within(card).getByRole("button", { name: "Keep Пошлая Молли & merge Poshlaja Molli" })).toBeEnabled();
    expect(within(card).getByRole("button", { name: "Keep Poshlaja Molli & merge Пошлая Молли" })).toBeEnabled();
    expect(within(card).getByRole("button", { name: "No, keep separate" })).toBeEnabled();
  });

  it("can keep the current artist and merge the existing MBID owner into it", async () => {
    let items = [poshlaja];
    let mergePath = "";
    let mergeBody: unknown;
    let releaseMerge!: () => void;
    const mergeGate = new Promise<void>((resolve) => {
      releaseMerge = resolve;
    });
    let getRequests = 0;
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => {
        getRequests += 1;
        return HttpResponse.json(pageResponse(items));
      }),
      http.patch("*/apis/web/v1/artist/:id", () =>
        HttpResponse.json(
          { error: "musicbrainz id already in use", existing_artist: poshlayaExisting },
          { status: 409 },
        ),
      ),
      http.post("*/apis/web/v1/artist/:id/merge", async ({ request }) => {
        mergePath = new URL(request.url).pathname;
        mergeBody = await request.json();
        await mergeGate;
        items = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const { queryClient } = renderPage();
    expect(await screen.findByRole("link", { name: "Poshlaja Molli" })).toBeInTheDocument();
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
    const user = userEvent.setup();

    const card = screen.getAllByRole("article")[0];
    await user.click(within(card).getByRole("button", { name: "Review" }));
    await user.type(
      within(card).getByLabelText("MusicBrainz ID for Poshlaja Molli"),
      "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
    );
    await user.click(within(card).getByRole("button", { name: "Save MBID" }));

    const mergeButton = await within(card).findByRole("button", {
      name: "Keep Poshlaja Molli & merge Пошлая Молли",
    });
    await user.click(mergeButton);

    await waitFor(() => expect(mergeBody).toEqual({ merge_from_id: 201, replace_image: false, transfer_mbid: true }));
    expect(mergePath).toBe("/apis/web/v1/artist/104/merge");
    expect(within(card).getByRole("button", { name: "Merging…" })).toBeDisabled();
    expect(within(card).getByRole("button", { name: "Keep Пошлая Молли & merge Poshlaja Molli" })).toBeDisabled();

    releaseMerge();
    expect(await screen.findByText("Merged Пошлая Молли into Poshlaja Molli.")).toBeInTheDocument();
    await waitFor(() => expect(getRequests).toBe(2));
    expect(screen.queryByRole("link", { name: "Poshlaja Molli" })).not.toBeInTheDocument();
    await waitFor(() => expect(invalidateSpy).toHaveBeenCalledWith());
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

  it("fetches candidates only for expanded ambiguous artists and renders variant A cards without images", async () => {
    const candidateRequests: URL[] = [];
    const imageRequests: URL[] = [];
    const shapedCandidates = [
      candidate({ aliases: ["placeo", "プラシーボ", "Placebo UK"] }),
      candidate({
        musicbrainz_id: "81b9963b-7ff7-47f7-9afb-fe454d8db43c",
        disambiguation: "70s Belgian jazz/funk band led by Marc Moulin",
        country: "BE",
        area: "Belgium",
        begin_date: "1971",
        end_date: "1976",
        ended: true,
        score: 75,
      }),
      candidate({
        musicbrainz_id: "42bc8760-1d32-43f2-b8c9-73b0d075341f",
        disambiguation: "rockabilly from Argentina",
        country: "AR",
        area: "Buenos Aires",
        type: null,
        begin_date: null,
        ended: true,
        score: 93,
      }),
      candidate({
        musicbrainz_id: "595e4e41-ff42-45f3-944e-78eb8d0dd7da",
        disambiguation: null,
        country: null,
        area: null,
        type: null,
        begin_date: null,
        ended: false,
        score: 89,
      }),
      candidate({
        musicbrainz_id: "993e33cc-e787-4290-80f3-abb0b1566f7c",
        disambiguation: "UK wave band of 1980s",
        country: "FR",
        area: null,
        type: "Person",
        gender: "female",
        begin_date: null,
        end_date: "1985",
        ended: true,
        score: 70,
        aliases: ["a"],
      }),
      candidate({
        musicbrainz_id: "0f5e1e6d-3a2b-4c7d-8e9f-0a1b2c3d4e5f",
        disambiguation: "Unrecognized country code",
        country: "X",
        area: "Somewhere",
        begin_date: "2000",
        score: 60,
      }),
    ];
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () =>
        HttpResponse.json(pageResponse([kanye, placebo, poshlaja, legacy])),
      ),
      http.get("*/image/*", ({ request }) => {
        imageRequests.push(new URL(request.url));
        return new HttpResponse(null, { status: 404 });
      }),
      http.get("*/apis/web/v1/artist/:id/resolution-candidates", ({ request }) => {
        candidateRequests.push(new URL(request.url));
        return HttpResponse.json(candidatesResponse(shapedCandidates));
      }),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Placebo" })).toBeInTheDocument();
    const cards = screen.getAllByRole("article");
    const user = userEvent.setup();

    await user.click(within(cards[0]).getByRole("button", { name: "Review" }));
    expect(within(cards[0]).getByText("Why it needs review")).toBeInTheDocument();
    expect(candidateRequests).toHaveLength(0);

    await user.click(within(cards[2]).getByRole("button", { name: "Review" }));
    await user.click(within(cards[3]).getByRole("button", { name: "Review" }));
    expect(candidateRequests).toHaveLength(0);

    await user.click(within(cards[1]).getByRole("button", { name: "Review" }));
    await waitFor(() => expect(candidateRequests).toHaveLength(1));

    const placeboCard = cards[1];
    expect(candidateRequests[0].pathname).toBe("/apis/web/v1/artist/102/resolution-candidates");
    const items = await within(placeboCard).findAllByRole("listitem");
    expect(items).toHaveLength(6);
    expect(placeboCard.querySelectorAll("img")).toHaveLength(0);
    expect(within(placeboCard).queryAllByRole("img")).toHaveLength(0);

    const summary = within(placeboCard).getByText("Paste MusicBrainz ID manually");
    expect(summary.closest("details")).not.toHaveAttribute("open");

    const first = items[0];
    expect(within(first).getByText("PL")).toBeInTheDocument();
    expect(within(first).getByText("Placebo")).toBeInTheDocument();
    expect(within(first).getByText("Group")).toBeInTheDocument();
    expect(within(first).getByText("UK alternative rock band")).toBeInTheDocument();
    expect(within(first).getByText("🇬🇧 United Kingdom · 1994–")).toBeInTheDocument();
    expect(within(first).getByText("Also known as: placeo, プラシーボ +1 more")).toBeInTheDocument();
    expect(within(first).getByText("MBZ score 100")).toBeInTheDocument();
    expect(within(first).getByText("c7bee23e…")).toBeInTheDocument();
    expect(within(first).getByRole("link", { name: /Open on MusicBrainz/ })).toHaveAttribute(
      "href",
      "https://musicbrainz.org/artist/c7bee23e-f9bb-4dee-b1e3-5d49f81cde11",
    );
    expect(within(first).getByRole("button", { name: "Use this artist" })).toBeEnabled();

    const second = items[1];
    expect(within(second).getByText("🇧🇪 Belgium · 1971–1976")).toBeInTheDocument();
    expect(within(second).getByText("MBZ score 75")).toBeInTheDocument();
    expect(within(second).queryByText(/Also known as/)).not.toBeInTheDocument();

    const third = items[2];
    expect(within(third).getByText("🇦🇷 Argentina · Buenos Aires · Ended")).toBeInTheDocument();
    expect(within(third).queryByText("Group")).not.toBeInTheDocument();

    const fourth = items[3];
    expect(within(fourth).getByText("No disambiguation")).toBeInTheDocument();
    expect(within(fourth).getByText("No country on MusicBrainz · Years unknown")).toBeInTheDocument();

    const fifth = items[4];
    expect(within(fifth).getByText("Person · female")).toBeInTheDocument();
    expect(within(fifth).getByText("🇫🇷 France · –1985")).toBeInTheDocument();
    expect(within(fifth).getByText("Also known as: a")).toBeInTheDocument();

    const sixth = items[5];
    expect(within(sixth).getByText("X · Somewhere · 2000–")).toBeInTheDocument();

    await user.click(within(placeboCard).getByRole("button", { name: "Close" }));
    expect(within(placeboCard).queryByText("UK alternative rock band")).not.toBeInTheDocument();
    expect(candidateRequests).toHaveLength(1);
    expect(imageRequests).toHaveLength(0);
  });

  it("shows a candidate loading skeleton while the snapshot request is pending", async () => {
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const candidateRequests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => HttpResponse.json(pageResponse([placebo]))),
      http.get("*/apis/web/v1/artist/:id/resolution-candidates", async ({ request }) => {
        candidateRequests.push(new URL(request.url));
        await gate;
        return HttpResponse.json(candidatesResponse([candidate()]));
      }),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Placebo" })).toBeInTheDocument();
    const card = screen.getAllByRole("article")[0];
    const user = userEvent.setup();

    await user.click(within(card).getByRole("button", { name: "Review" }));
    expect(within(card).getByRole("status", { name: "Loading MusicBrainz candidates" })).toBeInTheDocument();
    await waitFor(() => expect(candidateRequests).toHaveLength(1));

    release();
    expect(await within(card).findByText("UK alternative rock band")).toBeInTheDocument();
    expect(within(card).queryByLabelText("Loading MusicBrainz candidates")).not.toBeInTheDocument();
  });

  it("shows a candidate load error and retries", async () => {
    let attempts = 0;
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => HttpResponse.json(pageResponse([placebo]))),
      http.get("*/apis/web/v1/artist/:id/resolution-candidates", () => {
        attempts += 1;
        if (attempts === 1) {
          return HttpResponse.json({ error: "candidates unavailable" }, { status: 500 });
        }
        return HttpResponse.json(candidatesResponse([candidate()]));
      }),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Placebo" })).toBeInTheDocument();
    const card = screen.getAllByRole("article")[0];
    const user = userEvent.setup();

    await user.click(within(card).getByRole("button", { name: "Review" }));
    expect(await within(card).findByText("Error: candidates unavailable")).toBeInTheDocument();
    expect(within(card).queryByText("UK alternative rock band")).not.toBeInTheDocument();

    await user.click(within(card).getByRole("button", { name: "Retry" }));
    expect(await within(card).findByText("UK alternative rock band")).toBeInTheDocument();
    expect(attempts).toBe(2);
  });

  it("explains that candidates are still being collected for an empty unfetched snapshot", async () => {
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => HttpResponse.json(pageResponse([placebo]))),
      http.get("*/apis/web/v1/artist/:id/resolution-candidates", () => HttpResponse.json(candidatesResponse([], null))),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Placebo" })).toBeInTheDocument();
    const card = screen.getAllByRole("article")[0];
    const user = userEvent.setup();

    await user.click(within(card).getByRole("button", { name: "Review" }));
    expect(await within(card).findByText("Candidates are still being collected")).toBeInTheDocument();
    expect(
      within(card).getByText(
        "MusicBrainz candidates for this artist are being fetched in the background. Check back later.",
      ),
    ).toBeInTheDocument();
    expect(within(card).queryByRole("button", { name: "Retry" })).not.toBeInTheDocument();
  });

  it("shows an empty state for a fetched snapshot with no candidates", async () => {
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => HttpResponse.json(pageResponse([placebo]))),
      http.get("*/apis/web/v1/artist/:id/resolution-candidates", () =>
        HttpResponse.json(candidatesResponse([], 1760000000)),
      ),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Placebo" })).toBeInTheDocument();
    const card = screen.getAllByRole("article")[0];
    const user = userEvent.setup();

    await user.click(within(card).getByRole("button", { name: "Review" }));
    expect(await within(card).findByText("No MusicBrainz candidates saved")).toBeInTheDocument();
    expect(
      within(card).getByText(
        "The last snapshot did not contain any exact-name matches. Paste a MusicBrainz ID below if you know it.",
      ),
    ).toBeInTheDocument();
  });

  it("uses a chosen candidate MBID with saving state, notice, close and invalidation", async () => {
    let items = [placebo, poshlaja];
    let patchBody: unknown;
    let patchPath = "";
    let getRequests = 0;
    let release!: () => void;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const chosen = candidate({
      musicbrainz_id: "81b9963b-7ff7-47f7-9afb-fe454d8db43c",
      disambiguation: "70s Belgian jazz/funk band led by Marc Moulin",
      country: "BE",
      area: "Belgium",
      begin_date: "1971",
      end_date: "1976",
      ended: true,
      score: 75,
    });
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => {
        getRequests += 1;
        return HttpResponse.json(pageResponse(items));
      }),
      http.get("*/apis/web/v1/artist/:id/resolution-candidates", () =>
        HttpResponse.json(candidatesResponse([candidate(), chosen])),
      ),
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
    const card = screen.getAllByRole("article")[0];
    const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
    const user = userEvent.setup();

    await user.click(within(card).getByRole("button", { name: "Review" }));
    const listItems = await within(card).findAllByRole("listitem");
    await user.click(within(listItems[1]).getByRole("button", { name: "Use this artist" }));

    await waitFor(() => expect(patchBody).toEqual({ mbid: chosen.musicbrainz_id }));
    expect(patchPath).toBe("/apis/web/v1/artist/102");
    expect(within(listItems[1]).getByRole("button", { name: "Saving…" })).toBeDisabled();
    expect(within(listItems[0]).getByRole("button", { name: "Use this artist" })).toBeDisabled();
    expect(within(card).getByLabelText("MusicBrainz ID for Placebo")).toBeDisabled();
    const savingButtons = within(card).getAllByRole("button", { name: "Saving…" });
    expect(savingButtons).toHaveLength(2);
    for (const button of savingButtons) {
      expect(button).toBeDisabled();
    }

    release();
    expect(await screen.findByText("Saved MusicBrainz ID for Placebo.")).toBeInTheDocument();
    await waitFor(() => expect(getRequests).toBe(2));
    await waitFor(() => expect(screen.queryByRole("link", { name: "Placebo" })).not.toBeInTheDocument());
    expect(screen.getByRole("link", { name: "Poshlaja Molli" })).toBeInTheDocument();
    expect(screen.queryByText("Set MusicBrainz ID")).not.toBeInTheDocument();
    await waitFor(() => {
      expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["artist-resolution-candidates", 102] });
    });
  });

  it("shows candidate save errors in the dossier and re-enables controls", async () => {
    const candidateRequests: unknown[] = [];
    server.use(
      http.get("*/apis/web/v1/artists/unresolved", () => HttpResponse.json(pageResponse([placebo]))),
      http.get("*/apis/web/v1/artist/:id/resolution-candidates", () =>
        HttpResponse.json(
          candidatesResponse([candidate(), candidate({ musicbrainz_id: "81b9963b-7ff7-47f7-9afb-fe454d8db43c" })]),
        ),
      ),
      http.patch("*/apis/web/v1/artist/:id", async ({ request }) => {
        candidateRequests.push(await request.json());
        return HttpResponse.json({ error: "failed to update artist" }, { status: 500 });
      }),
    );

    renderPage();
    expect(await screen.findByRole("link", { name: "Placebo" })).toBeInTheDocument();
    const card = screen.getAllByRole("article")[0];
    const user = userEvent.setup();

    await user.click(within(card).getByRole("button", { name: "Review" }));
    const listItems = await within(card).findAllByRole("listitem");
    await user.click(within(listItems[0]).getByRole("button", { name: "Use this artist" }));

    expect(await within(card).findByRole("alert")).toHaveTextContent("failed to update artist");
    expect(candidateRequests).toEqual([{ mbid: "c7bee23e-f9bb-4dee-b1e3-5d49f81cde11" }]);
    expect(within(listItems[0]).getByRole("button", { name: "Use this artist" })).toBeEnabled();
    expect(within(listItems[1]).getByRole("button", { name: "Use this artist" })).toBeEnabled();
    expect(within(card).getByLabelText("MusicBrainz ID for Placebo")).toBeEnabled();
    expect(within(card).getByRole("button", { name: "Save MBID" })).toBeEnabled();
    expect(within(card).getByRole("link", { name: "Placebo" })).toBeInTheDocument();
  });
});
