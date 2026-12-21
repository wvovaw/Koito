import type { ArtistCountriesResponse } from "~/shared/api/client";

import { countryName } from "~/shared/lib/countryName";

export function artistCountLabel(count: number): string {
  return `${count} ${count === 1 ? "artist" : "artists"}`;
}

export function isUnknownCountry(country: string | null): boolean {
  return country?.toLowerCase() === "unknown";
}

export function buildCountryCounts(mapData: ArtistCountriesResponse | null): Record<string, number> {
  const result: Record<string, number> = {};
  for (const c of mapData?.countries ?? []) {
    result[c.country.toUpperCase()] = c.artist_count;
  }
  return result;
}

export function getExtraCountries(mapData: ArtistCountriesResponse | null, shapeCodes: Set<string>) {
  return (mapData?.countries ?? []).filter((c) => !shapeCodes.has(c.country.toUpperCase()));
}

export function getSelectedCountryName(selectedCountry: string | null): string {
  if (!selectedCountry) return "";
  return isUnknownCountry(selectedCountry) ? "Unknown" : countryName(selectedCountry);
}

export function getSelectedCountryCount(
  mapData: ArtistCountriesResponse | null,
  selectedCountry: string | null,
): number {
  if (!selectedCountry) return 0;
  if (isUnknownCountry(selectedCountry)) return mapData?.unknown_artist_count ?? 0;
  return mapData?.countries.find((c) => c.country.toUpperCase() === selectedCountry.toUpperCase())?.artist_count ?? 0;
}

export function hasNoArtists(mapData: ArtistCountriesResponse | null): boolean {
  if (mapData === null) return false;
  const unknownCount = mapData.unknown_artist_count ?? 0;
  return unknownCount === 0 && mapData.countries.reduce((sum, c) => sum + c.artist_count, 0) === 0;
}
