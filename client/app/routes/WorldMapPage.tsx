import { useEffect, useMemo, useState } from "react";
import { Link, useLocation, useNavigate } from "react-router";
import { type Artist, type PaginatedResponse, type Ranked } from "api/api";
import PeriodControls from "~/components/PeriodControls";
import TopItemList from "~/components/TopItemList";
import WorldMap, { artistCountLabel } from "~/components/WorldMap";
import { countryName } from "~/utils/countryName";
import { getMapCountries } from "~/utils/worldMap";

interface CountryCount {
  country: string;
  artist_count: number;
}

interface ArtistCountriesResponse {
  countries: CountryCount[];
  unknown_artist_count: number;
  // Артисты с MusicBrainz ID, чья страна ещё определяется, и идёт ли
  // дозаправка прямо сейчас.
  pending_artist_count: number;
  country_backfill_active: boolean;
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
  const [artistsData, setArtistsData] = useState<
    PaginatedResponse<Ranked<Artist>> | null
  >(null);
  const [search, setSearch] = useState(qParam);
  const [refreshToken, setRefreshToken] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    fetch(
      `/apis/web/v1/artist-countries${timeframeQuery ? `?${timeframeQuery}` : ""}`,
      { signal: controller.signal },
    )
      .then((res) => {
        if (!res.ok) throw new Error("Failed to load artist countries");
        return res.json() as Promise<ArtistCountriesResponse>;
      })
      .then((data) => {
        setMapData(data);
        // Пока дозаправка стран идёт, карта заметно меняется — перезапрашиваем.
        if (data.country_backfill_active) {
          timer = setTimeout(() => setRefreshToken((t) => t + 1), 15000);
        }
      })
      .catch(() => {});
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

    const params = new URLSearchParams(timeframeQuery);
    if (qParam) params.set("q", qParam);
    params.set("page", String(currentPage));
    params.set("limit", "20");

    fetch(
      `/apis/web/v1/artist-countries/${encodeURIComponent(selectedCountry)}/artists?${params.toString()}`,
      { signal: controller.signal },
    )
      .then((res) => {
        if (!res.ok) throw new Error("Failed to load artists");
        return res.json() as Promise<PaginatedResponse<Ranked<Artist>>>;
      })
      .then((data) => setArtistsData(data))
      .catch(() => {});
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

  const shapeCodes = useMemo(
    () => new Set(getMapCountries().map((c) => c.code)),
    [],
  );

  const extraCountries = (mapData?.countries ?? []).filter(
    (c) => !shapeCodes.has(c.country.toUpperCase()),
  );

  const unknownCount = mapData?.unknown_artist_count ?? 0;
  const selectedName = selectedCountry
    ? selectedIsUnknown
      ? "Unknown"
      : countryName(selectedCountry)
    : "";
  const selectedCount = selectedIsUnknown
    ? unknownCount
    : (mapData?.countries.find(
        (c) => c.country.toUpperCase() === selectedCountry?.toUpperCase(),
      )?.artist_count ?? 0);

  const noArtists =
    mapData !== null &&
    unknownCount === 0 &&
    mapData.countries.reduce((sum, c) => sum + c.artist_count, 0) === 0;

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
          <WorldMap
            counts={counts}
            selected={selectedCountry}
            onSelect={selectCountry}
          />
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
              Determining countries from MusicBrainz…{" "}
              {artistCountLabel(mapData.pending_artist_count)} left
            </p>
          )}
          {noArtists && (
            <p className="mt-4 text-sm text-(--color-fg-secondary)">
              No artists in this period
            </p>
          )}
        </div>
        {selectedCountry && (
          <div className="mt-8 flex flex-col gap-4 text-sm md:text-[16px] w-full max-w-[1000px]">
            <h2>
              {selectedName} — {artistCountLabel(selectedCount)}
            </h2>
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search artists"
              className="px-3 py-2 rounded border border-(--color-bg-tertiary) bg-(--color-bg) w-full sm:w-80"
            />
            {artistsData && (
              <div className="flex flex-col gap-5 w-full">
                <div className="flex gap-15 mx-auto">
                  <button
                    className="default"
                    onClick={() => setPage(currentPage - 1)}
                    disabled={currentPage <= 1}
                  >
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
                <TopItemList
                  ranked
                  separators
                  data={artistsData}
                  className="w-full"
                  type="artist"
                  slug=""
                />
                <div className="flex gap-15 mx-auto">
                  <button
                    className="default"
                    onClick={() => setPage(currentPage - 1)}
                    disabled={currentPage <= 1}
                  >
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
