import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { createQueryClient } from "~/shared/providers/queryClient";

import { artistAlpha } from "../../../../test/mocks/fixtures";
import { server } from "../../../../test/mocks/server";
import { artistCountriesQueryOptions, countryArtistsQueryOptions } from "./queries";

const countriesFixture = {
  countries: [
    { country: "US", artist_count: 2 },
    { country: "SU", artist_count: 1 },
  ],
  unknown_artist_count: 1,
  pending_artist_count: 0,
  country_backfill_active: false,
};

const artistsFixture = {
  items: [{ item: artistAlpha, rank: 1 }],
  total_record_count: 1,
  has_next_page: true,
  current_page: 2,
  items_per_page: 20,
};

function createTestClient() {
  return createQueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } });
}

describe("world-map API queries", () => {
  it("fetches countries and country artists through the typed client with parsed params", async () => {
    const mapRequests: URL[] = [];
    const artistRequests: URL[] = [];
    server.use(
      http.get("*/apis/web/v1/artist-countries", ({ request }) => {
        mapRequests.push(new URL(request.url));
        return HttpResponse.json(countriesFixture);
      }),
      http.get("*/apis/web/v1/artist-countries/:country/artists", ({ request }) => {
        artistRequests.push(new URL(request.url));
        return HttpResponse.json(artistsFixture);
      }),
    );
    const client = createTestClient();

    await expect(client.fetchQuery(artistCountriesQueryOptions("period=week&year=2026"))).resolves.toEqual(
      countriesFixture,
    );
    await expect(
      client.fetchQuery(countryArtistsQueryOptions("US", "period=week&year=2026", "ada", 2)),
    ).resolves.toEqual(artistsFixture);

    expect(mapRequests).toHaveLength(1);
    expect(mapRequests[0].pathname).toBe("/apis/web/v1/artist-countries");
    expect(mapRequests[0].search).toBe("?period=week&year=2026");
    expect(artistRequests).toHaveLength(1);
    expect(artistRequests[0].pathname).toBe("/apis/web/v1/artist-countries/US/artists");
    expect(artistRequests[0].search).toBe("?period=week&year=2026&q=ada&page=2&limit=20");
  });

  it("configures backfill polling and disables country artists without a country", () => {
    const options = artistCountriesQueryOptions("period=month");
    expect(options.queryKey).toEqual(["artist-countries", "period=month"]);
    expect(options.placeholderData).toEqual(expect.any(Function));

    const refetchInterval = options.refetchInterval;
    expect(typeof refetchInterval).toBe("function");
    if (typeof refetchInterval !== "function") {
      throw new Error("expected refetchInterval to be a function");
    }
    type QueryArg = Parameters<typeof refetchInterval>[0];
    const withActive = {
      state: { data: { ...countriesFixture, country_backfill_active: true } },
    } as unknown as QueryArg;
    const withInactive = { state: { data: countriesFixture } } as unknown as QueryArg;
    const withoutData = { state: { data: undefined } } as unknown as QueryArg;

    expect(refetchInterval(withActive)).toBe(15000);
    expect(refetchInterval(withInactive)).toBe(false);
    expect(refetchInterval(withoutData)).toBe(false);

    expect(countryArtistsQueryOptions(null, "period=week", "", 1)).toMatchObject({
      enabled: false,
      queryKey: ["artist-countries", null, "period=week", "", 1],
    });
  });
});
