import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { Link, useLocation, useNavigate } from "react-router";

import PeriodControls from "~/components/PeriodControls";
import { countryName } from "~/shared/lib/countryName";
import { getMapCountries } from "~/shared/lib/worldMap";

import { artistCountriesQueryOptions, countryArtistsQueryOptions } from "../api/queries";
import {
  getCurrentPage,
  getTimeframeQueryString,
  withCountrySearchParams,
  withPageSearchParams,
  withSearchQueryParams,
} from "../model/query";
import {
  artistCountLabel,
  buildCountryCounts,
  getExtraCountries,
  getSelectedCountryCount,
  getSelectedCountryName,
  hasNoArtists,
  isUnknownCountry,
} from "../model/selectors";
import CountryArtistsSection from "./CountryArtistsSection";
import WorldMap from "./WorldMap";

export function WorldMapPage() {
  const pgTitle = "World Map - Koito";

  const location = useLocation();
  const navigate = useNavigate();

  const currentParams = new URLSearchParams(location.search);

  const timeframeQuery = getTimeframeQueryString(currentParams);

  const selectedCountry = currentParams.get("country");
  const selectedIsUnknown = isUnknownCountry(selectedCountry);
  const qParam = currentParams.get("q") ?? "";
  const currentPage = getCurrentPage(currentParams);

  const [search, setSearch] = useState(qParam);

  const mapQuery = useQuery(artistCountriesQueryOptions(timeframeQuery));
  const mapData = mapQuery.data ?? null;

  const artistsQuery = useQuery(countryArtistsQueryOptions(selectedCountry, timeframeQuery, qParam, currentPage));
  const artistsData = selectedCountry ? (artistsQuery.data ?? null) : null;

  useEffect(() => {
    setSearch(qParam);
  }, [qParam, selectedCountry]);

  useEffect(() => {
    if (!selectedCountry || search === qParam) return;
    const timer = setTimeout(() => {
      const nextParams = withSearchQueryParams(new URLSearchParams(location.search), search);
      navigate(`${location.pathname}?${nextParams.toString()}`, {
        replace: false,
      });
    }, 300);
    return () => clearTimeout(timer);
  }, [search, qParam, selectedCountry, location.search, location.pathname, navigate]);

  const counts = useMemo(() => buildCountryCounts(mapData), [mapData]);

  const shapeCodes = useMemo(() => new Set(getMapCountries().map((c) => c.code)), []);

  const extraCountries = getExtraCountries(mapData, shapeCodes);

  const unknownCount = mapData?.unknown_artist_count ?? 0;
  const selectedName = getSelectedCountryName(selectedCountry);
  const selectedCount = getSelectedCountryCount(mapData, selectedCountry);

  const noArtists = hasNoArtists(mapData);

  const selectCountry = (code: string) => {
    setSearch("");
    const nextParams = withCountrySearchParams(currentParams, code);
    navigate(`${location.pathname}?${nextParams.toString()}`, {
      replace: false,
    });
  };

  const countryLink = (code: string) => {
    const nextParams = withCountrySearchParams(currentParams, code);
    return `${location.pathname}?${nextParams.toString()}`;
  };

  const setPage = (nextPage: number) => {
    const nextParams = withPageSearchParams(currentParams, nextPage);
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
          {mapQuery.isError && <p className="error">Error: {mapQuery.error.message}</p>}
          {mapData?.country_backfill_active && (
            <p className="mt-3 text-sm text-(--color-fg-secondary)">
              Determining countries from MusicBrainz… {artistCountLabel(mapData.pending_artist_count)} left
            </p>
          )}
          {noArtists && <p className="mt-4 text-sm text-(--color-fg-secondary)">No artists in this period</p>}
        </div>
        {selectedCountry && (
          <CountryArtistsSection
            selectedName={selectedName}
            selectedCount={selectedCount}
            search={search}
            onSearchChange={setSearch}
            errorMessage={artistsQuery.isError ? artistsQuery.error.message : null}
            artistsData={artistsData}
            currentPage={currentPage}
            onPage={setPage}
          />
        )}
      </div>
    </div>
  );
}
