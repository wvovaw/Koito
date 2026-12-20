import { useEffect, useMemo, useState } from "react";
import { Link, useLocation, useNavigate } from "react-router";

import PeriodControls from "~/components/PeriodControls";
import TopItemList from "~/components/TopItemList";
import WorldMap, { artistCountLabel } from "~/components/WorldMap";
import {
  apiClient,
  unwrap,
  type ArtistCountriesResponse,
  type PaginatedArtistsResponse,
  type Period,
} from "~/shared/api/client";
import { countryName } from "~/utils/countryName";
import { getMapCountries } from "~/utils/worldMap";

type TimeframeQuery = {
  period?: Period;
  year?: number;
  month?: number;
  week?: number;
};

function parseTimeframeQuery(params: URLSearchParams): TimeframeQuery {
  const query: TimeframeQuery = {};
  const period = params.get("period");
  if (period) query.period = period as Period;
  for (const key of ["year", "month", "week"] as const) {
    const value = params.get(key);
    if (value) query[key] = Number(value);
  }
  return query;
}

export default function WorldMapPage() {
  const pgTitle = "World Map - Koito";

  const location = useLocation();
  const navigate = useNavigate();

  const currentParams = new URLSearchParams(location.search);

  const timeframeParams = new URLSearchParams();
  for (const key of ["period", "year", "month", "week"]) {
    const value = currentParams.get(key);
    if (value) timeframeParams.set(key, value);
  }
  const timeframeQuery = timeframeParams.toString();

  const selectedCountry = currentParams.get("country");
  const selectedIsUnknown = selectedCountry?.toLowerCase() === "unknown";
  const qParam = currentParams.get("q") ?? "";
  const currentPage = parseInt(currentParams.get("page") || "1", 10);

  const [mapData, setMapData] = useState<ArtistCountriesResponse | null>(null);
  const [artistsData, setArtistsData] = useState<PaginatedArtistsResponse | null>(null);
  const [search, setSearch] = useState(qParam);
  const [refreshToken, setRefreshToken] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const loadMap = async () => {
      try {
        const data = await unwrap(
          await apiClient.GET("/apis/web/v1/artist-countries", {
            params: { query: parseTimeframeQuery(new URLSearchParams(timeframeQuery)) },
            signal: controller.signal,
          }),
        );
        setMapData(data);
        // Пока дозаправка стран идёт, карта заметно меняется — перезапрашиваем.
        if (data.country_backfill_active) {
          timer = setTimeout(() => setRefreshToken((t) => t + 1), 15000);
        }
      } catch {
        // Keep the previous map data when a request fails or is aborted.
      }
    };
    void loadMap();
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [timeframeQuery, refreshToken]);

  useEffect(() => {
    if (!selectedCountry) {
      setArtistsData(null);
      return;
    }
    const controller = new AbortController();
    setArtistsData(null);

    const query = {
      ...parseTimeframeQuery(new URLSearchParams(timeframeQuery)),
      ...(qParam ? { q: qParam } : {}),
      page: currentPage,
      limit: 20,
    };

    const loadArtists = async () => {
      try {
        const data = await unwrap(
          await apiClient.GET("/apis/web/v1/artist-countries/{country}/artists", {
            params: { path: { country: selectedCountry }, query },
            signal: controller.signal,
          }),
        );
        setArtistsData(data);
      } catch {
        // Keep the list empty when a request fails or is aborted.
      }
    };
    void loadArtists();
    return () => controller.abort();
  }, [selectedCountry, timeframeQuery, qParam, currentPage]);

  useEffect(() => {
    setSearch(qParam);
  }, [qParam, selectedCountry]);

  useEffect(() => {
    if (!selectedCountry || search === qParam) return;
    const timer = setTimeout(() => {
      const nextParams = new URLSearchParams(location.search);
      if (search) {
        nextParams.set("q", search);
      } else {
        nextParams.delete("q");
      }
      nextParams.delete("page");
      navigate(`${location.pathname}?${nextParams.toString()}`, {
        replace: false,
      });
    }, 300);
    return () => clearTimeout(timer);
  }, [search, qParam, selectedCountry, location.search, location.pathname, navigate]);

  const counts = useMemo(() => {
    const result: Record<string, number> = {};
    for (const c of mapData?.countries ?? []) {
      result[c.country.toUpperCase()] = c.artist_count;
    }
    return result;
  }, [mapData]);

  const shapeCodes = useMemo(() => new Set(getMapCountries().map((c) => c.code)), []);

  const extraCountries = (mapData?.countries ?? []).filter((c) => !shapeCodes.has(c.country.toUpperCase()));

  const unknownCount = mapData?.unknown_artist_count ?? 0;
  const selectedName = selectedCountry ? (selectedIsUnknown ? "Unknown" : countryName(selectedCountry)) : "";
  const selectedCount = selectedIsUnknown
    ? unknownCount
    : (mapData?.countries.find((c) => c.country.toUpperCase() === selectedCountry?.toUpperCase())?.artist_count ?? 0);

  const noArtists =
    mapData !== null && unknownCount === 0 && mapData.countries.reduce((sum, c) => sum + c.artist_count, 0) === 0;

  const selectCountry = (code: string) => {
    setSearch("");
    const nextParams = new URLSearchParams(location.search);
    nextParams.set("country", code);
    nextParams.delete("q");
    nextParams.delete("page");
    navigate(`${location.pathname}?${nextParams.toString()}`, {
      replace: false,
    });
  };

  const countryLink = (code: string) => {
    const nextParams = new URLSearchParams(location.search);
    nextParams.set("country", code);
    nextParams.delete("q");
    nextParams.delete("page");
    return `${location.pathname}?${nextParams.toString()}`;
  };

  const setPage = (nextPage: number) => {
    const nextParams = new URLSearchParams(location.search);
    nextParams.set("page", String(nextPage));
    navigate(`${location.pathname}?${nextParams.toString()}`, {
      replace: false,
    });
  };

  return (
    <div className="w-full min-h-screen">
      <title>{pgTitle}</title>
      <meta property="og:title" content={pgTitle} />
      <meta name="description" content={pgTitle} />
      <div className="w-(100%-3) sm:w-17/20 mx-auto ml-3 sm:ml-18 mt-6 sm:mt-12">
        <h1>World Map</h1>
        <PeriodControls defaultPeriod="all_time" resetParams={["country", "q"]} />
        <div className="mt-10 sm:mt-16 w-full max-w-[1000px]">
          <WorldMap counts={counts} selected={selectedCountry} onSelect={selectCountry} />
          <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm md:text-[16px]">
            <button
              type="button"
              onClick={() => selectCountry("unknown")}
              className={`underline ${selectedIsUnknown ? "text-(--color-primary)" : ""}`}
            >
              Unknown — {artistCountLabel(unknownCount)}
            </button>
            {extraCountries.map((c) => (
              <Link
                key={c.country}
                to={countryLink(c.country)}
                onClick={() => setSearch("")}
                className="underline text-(--color-fg-secondary) hover:text-(--color-fg)"
              >
                {countryName(c.country)} — {artistCountLabel(c.artist_count)}
              </Link>
            ))}
          </div>
          {mapData?.country_backfill_active && (
            <p className="mt-3 text-sm text-(--color-fg-secondary)">
              Determining countries from MusicBrainz… {artistCountLabel(mapData.pending_artist_count)} left
            </p>
          )}
          {noArtists && <p className="mt-4 text-sm text-(--color-fg-secondary)">No artists in this period</p>}
        </div>
        {selectedCountry && (
          <div className="mt-8 flex flex-col gap-4 text-sm md:text-[16px] w-full max-w-[1000px]">
            <h2>
              {selectedName} — {artistCountLabel(selectedCount)}
            </h2>
            <input
              type="text"
              aria-label="Search artists"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search artists"
              className="px-3 py-2 rounded border border-(--color-bg-tertiary) bg-(--color-bg) w-full sm:w-80"
            />
            {artistsData && (
              <div className="flex flex-col gap-5 w-full">
                <div className="flex gap-15 mx-auto">
                  <button className="default" onClick={() => setPage(currentPage - 1)} disabled={currentPage <= 1}>
                    Prev
                  </button>
                  <button
                    className="default"
                    onClick={() => setPage(currentPage + 1)}
                    disabled={!artistsData.has_next_page}
                  >
                    Next
                  </button>
                </div>
                <TopItemList ranked separators data={artistsData} className="w-full" type="artist" slug="" />
                <div className="flex gap-15 mx-auto">
                  <button className="default" onClick={() => setPage(currentPage - 1)} disabled={currentPage <= 1}>
                    Prev
                  </button>
                  <button
                    className="default"
                    onClick={() => setPage(currentPage + 1)}
                    disabled={!artistsData.has_next_page}
                  >
                    Next
                  </button>
                </div>
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
