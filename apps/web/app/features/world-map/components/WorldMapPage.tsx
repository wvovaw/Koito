import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { useLocation, useNavigate } from "react-router";

import PeriodControls from "~/components/PeriodControls";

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
  getSelectedCountryCount,
  getSelectedCountryName,
  hasNoArtists,
} from "../model/selectors";
import CountryArtistsSection from "./CountryArtistsSection";
import LazyWorldMap from "./LazyWorldMap";

export function WorldMapPage() {
  const pgTitle = "World Map - Koito";

  const location = useLocation();
  const navigate = useNavigate();

  const currentParams = new URLSearchParams(location.search);

  const timeframeQuery = getTimeframeQueryString(currentParams);

  const selectedCountry = currentParams.get("country");
  const qParam = currentParams.get("q") ?? "";
  const currentPage = getCurrentPage(currentParams);

  const syncKey = `${selectedCountry ?? ""}\u0000${qParam}`;
  const [searchState, setSearchState] = useState({ key: syncKey, value: qParam });
  if (searchState.key !== syncKey) {
    setSearchState({ key: syncKey, value: qParam });
  }
  const search = searchState.value;
  const setSearch = (value: string) => setSearchState((state) => ({ ...state, value }));

  const mapQuery = useQuery(artistCountriesQueryOptions(timeframeQuery));
  const mapData = mapQuery.data ?? null;

  const artistsQuery = useQuery(countryArtistsQueryOptions(selectedCountry, timeframeQuery, qParam, currentPage));
  const artistsData = selectedCountry ? (artistsQuery.data ?? null) : null;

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
      <div className="w-[calc(100%-0.75rem)] sm:w-17/20 mx-auto ml-3 sm:ml-18 mt-6 sm:mt-12">
        <h1>World Map</h1>
        <PeriodControls defaultPeriod="all_time" resetParams={["country", "q"]} />
        <div className="mt-10 sm:mt-16 w-full max-w-[1000px]">
          <LazyWorldMap
            counts={counts}
            mapData={mapData}
            selected={selectedCountry}
            onSelect={selectCountry}
            countryLink={countryLink}
            onClearSearch={() => setSearch("")}
          />
          {mapQuery.isError && <p className="text-error">Error: {mapQuery.error.message}</p>}
          {mapData?.country_backfill_active && (
            <p className="mt-3 text-sm text-fg-secondary">
              Determining countries from MusicBrainz… {artistCountLabel(mapData.pending_artist_count)} left
            </p>
          )}
          {noArtists && <p className="mt-4 text-sm text-fg-secondary">No artists in this period</p>}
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
